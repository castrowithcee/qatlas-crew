package remote

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode"
)

const (
	// maxIncludeDepth is READCONF_MAX_DEPTH of OpenSSH.
	maxIncludeDepth = 16
	maxConfigSize   = 1 << 20
	maxConfigReads  = 1000 // files that include each other over and over
)

// ConfigHost is a name of an ssh configuration that can be a target.
type ConfigHost struct {
	Name string
	File string // that names it first
}

// DefaultSSHConfig is the file ssh of this user reads, "" without a home.
func DefaultSSHConfig() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".ssh", "config")
}

// maxConfigPath bounds the path of a file of its own.
const maxConfigPath = 4096

// OwnSSHConfig is the file as a machine saves it: absolute, and "" for the usual
// one, which ssh reads by itself together with that of the system.
func OwnSSHConfig(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if abs == DefaultSSHConfig() {
		return "", nil
	}
	return abs, checkConfigPath(abs)
}

func checkConfigPath(path string) error {
	if len(path) > maxConfigPath || !plain(path) || !filepath.IsAbs(path) {
		return fmt.Errorf("the path of the ssh config file must be absolute, at most %d bytes and contain no control characters", maxConfigPath)
	}
	return nil
}

// configReadable says why ssh cannot be started with this file.
func configReadable(path string) error {
	if err := checkConfigPath(path); err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("%s is not a regular file", path)
	}
	if err == nil {
		var f *os.File
		if f, err = os.Open(path); err == nil {
			err = f.Close()
		}
	}
	if err != nil {
		return fmt.Errorf("cannot read the ssh config file of this machine: %w", err)
	}
	return nil
}

// Command is the ssh command people can copy to reach target the way qcrew does. program is "" for the ssh in PATH.
func Command(program, sshConfig, target string) string {
	cmd := programWord(program)
	if sshConfig != "" {
		cmd += " -F " + PathWord(sshConfig)
	}
	return cmd + " -- " + Word(target)
}

// programWord is program as the first word of a command line. On Windows that is PowerShell, which needs & to run a
// quoted path.
func programWord(program string) string {
	if program == "" {
		return "ssh"
	}
	w := Word(program)
	if w == program || runtime.GOOS != "windows" {
		return w
	}
	return "& '" + strings.ReplaceAll(program, "'", "''") + "'"
}

// PathWord is Word for a local path, which on Windows takes double quotes.
func PathWord(path string) string {
	if w := Word(path); w == path || runtime.GOOS != "windows" {
		return w
	}
	return `"` + path + `"`
}

// ReadSSHConfig lists the names behind Host in file and in all it includes, as
// OpenSSH follows Include. Below a Host line an Include only counts for the names
// that line matches. Whether another Match than "all" applies is not known here, so
// its names are listed. It only reads: it runs nothing and keeps nothing but
// names and paths. unread are the files that could not be read, or not in full.
// A missing file is none of them.
func ReadSSHConfig(file string) (hosts []ConfigHost, unread []string) {
	home, _ := os.UserHomeDir()
	r := &configReader{home: home, files: map[string]bool{}, names: map[string]bool{}}
	r.read(file, 0, nil)
	return r.hosts, r.unread
}

type configReader struct {
	home         string
	files, names map[string]bool // seen, files with the blocks around them
	reads        int
	hosts        []ConfigHost
	unread       []string
}

func (r *configReader) fail(path string) {
	if !slices.Contains(r.unread, path) {
		r.unread = append(r.unread, path)
	}
}

// read takes one file. within are the Host lines its Include stands below. Each
// file is read once for the same ones, which also ends a circle of includes.
func (r *configReader) read(path string, depth int, within []string) {
	key, err := filepath.EvalSymlinks(path)
	if err != nil {
		key = filepath.Clean(path)
	}
	key += "\x00" + strings.Join(within, "\x00")
	if r.files[key] {
		return
	}
	if r.reads++; depth > maxIncludeDepth || r.reads > maxConfigReads {
		r.fail(path)
		return
	}
	r.files[key] = true
	data, err := readLimited(path)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		r.fail(path)
		return
	}
	block := within
	for _, line := range strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n") {
		keyword, args := configLine(line)
		switch keyword {
		case "host":
			r.add(args, path, within)
			block = within
			if line := strings.Join(args, " "); !slices.Contains(within, line) {
				block = append(slices.Clip(within), line)
			}
		case "match":
			block = within
		case "include":
			for _, pattern := range args {
				r.include(pattern, depth, block)
			}
		}
	}
}

// readLimited reads a regular file, so that a pipe or device cannot hold up the reader.
func readLimited(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxConfigSize+1))
	if err == nil && len(data) > maxConfigSize {
		err = errors.New("too large")
	}
	return data, err
}

func (r *configReader) add(names []string, file string, within []string) {
	for _, name := range names {
		applies := !slices.ContainsFunc(within, func(line string) bool { return !hostMatches(line, name) })
		if applies && !r.names[name] && usableName(name) {
			r.names[name] = true
			r.hosts = append(r.hosts, ConfigHost{Name: name, File: file})
		}
	}
}

// hostMatches says whether the patterns of a Host line apply to a name.
func hostMatches(line, name string) bool {
	found := false
	for _, pattern := range strings.Fields(line) {
		pattern, not := strings.CutPrefix(pattern, "!")
		if wildMatch(strings.ToLower(pattern), strings.ToLower(name)) {
			if not {
				return false
			}
			found = true
		}
	}
	return found
}

// wildMatch knows * and ? like OpenSSH, and unlike path.Match nothing else. It goes
// back to the last * only, so that no pattern takes long.
func wildMatch(pattern, s string) bool {
	p, i, star, from := 0, 0, -1, 0
	for i < len(s) {
		switch {
		case p < len(pattern) && pattern[p] == '*':
			star, from = p, i
			p++
		case p < len(pattern) && (pattern[p] == '?' || pattern[p] == s[i]):
			p++
			i++
		case star >= 0:
			from++
			p, i = star+1, from
		default:
			return false
		}
	}
	return strings.Trim(pattern[p:], "*") == ""
}

// usableName leaves out patterns and what ssh would refuse or read as something
// else than a name: an option, a user, a URI.
func usableName(name string) bool {
	return CheckTarget(name) == nil && !strings.ContainsAny(name, "*?!@'`\"$\\;&<>|(){}") &&
		!strings.ContainsFunc(name, unicode.IsSpace) && !strings.HasPrefix(name, "ssh://")
}

// configLine splits a line into its keyword in lower case and its arguments.
func configLine(line string) (keyword string, args []string) {
	line = strings.TrimSpace(line)
	end := strings.IndexAny(line, " \t=")
	if end < 0 || line[0] == '#' {
		return "", nil
	}
	rest := strings.TrimLeft(line[end:], " \t")
	rest = strings.TrimPrefix(rest, "=")
	args, ok := configArgs(rest)
	if !ok {
		return "", nil
	}
	return strings.ToLower(strings.Trim(line[:end], `"`)), args
}

// configArgs splits arguments as argv_split of OpenSSH does: quotes group, a
// backslash only escapes quotes, itself and outside of quotes a space, so that
// Windows paths stay as they are. ok is false for a quote that stays open.
func configArgs(s string) (args []string, ok bool) {
	var word strings.Builder
	var quote byte
	started := false
	end := func() {
		if started {
			args = append(args, word.String())
			word.Reset()
			started = false
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case escapes(s[i:], quote):
			i++
			word.WriteByte(s[i])
		case quote == 0 && (c == ' ' || c == '\t'):
			end()
			continue
		case quote == 0 && c == '#' && !started:
			return args, true
		case quote == 0 && (c == '"' || c == '\''):
			quote = c
		case c == quote:
			quote = 0
		default:
			word.WriteByte(c)
		}
		started = true
	}
	end()
	return args, quote == 0
}

// escapes reports that s starts with a backslash that takes away what the next
// character means.
func escapes(s string, quote byte) bool {
	return len(s) > 1 && s[0] == '\\' && (strings.IndexByte(`'"\`, s[1]) >= 0 || quote == 0 && s[1] == ' ')
}

func (r *configReader) include(pattern string, depth int, within []string) {
	path, ok := r.expand(pattern)
	if !ok {
		r.fail(pattern)
		return
	}
	matches, err := filepath.Glob(path)
	if err != nil {
		r.fail(pattern)
		return
	}
	for _, match := range matches {
		if !hiddenFromGlob(path, match) {
			r.read(match, depth+1, within)
		}
	}
}

// expand turns an argument of Include into a path or pattern. Relative ones
// start in ~/.ssh, in included files too.
func (r *configReader) expand(pattern string) (string, bool) {
	var out strings.Builder
	for i := 0; i < len(pattern); i++ {
		switch rest := pattern[i:]; {
		case strings.HasPrefix(rest, "${"):
			name, _, closed := strings.Cut(rest[2:], "}")
			value, set := os.LookupEnv(name)
			if !closed || !set {
				return "", false
			}
			out.WriteString(value)
			i += len(name) + 2
		case strings.HasPrefix(rest, "%%"):
			out.WriteByte('%')
			i++
		case strings.HasPrefix(rest, "%d"):
			out.WriteString(r.home)
			i++
		case rest[0] == '%': // depends on the host or the connection
			return "", false
		default:
			out.WriteByte(rest[0])
		}
	}
	return r.absolute(out.String())
}

func (r *configReader) absolute(path string) (string, bool) {
	if rest, tilde := strings.CutPrefix(path, "~"); tilde {
		end := strings.IndexAny(rest, "/"+string(filepath.Separator))
		if end < 0 {
			end = len(rest)
		}
		home := r.home
		if name := rest[:end]; name != "" {
			u, err := user.Lookup(name)
			if err != nil {
				return "", false
			}
			home = u.HomeDir
		}
		return filepath.Join(home, rest[end:]), home != ""
	}
	if filepath.IsAbs(path) || path != "" && os.IsPathSeparator(path[0]) {
		return path, true
	}
	return filepath.Join(r.home, ".ssh", path), r.home != "" && path != ""
}

// hiddenFromGlob reports a match that only Go finds: in glob(3) a wildcard
// takes no leading dot.
func hiddenFromGlob(pattern, match string) bool {
	p, m := strings.Split(filepath.ToSlash(pattern), "/"), strings.Split(filepath.ToSlash(match), "/")
	for i := 0; i < min(len(p), len(m)); i++ {
		if strings.ContainsAny(p[i], "*?[") && strings.HasPrefix(m[i], ".") && !strings.HasPrefix(p[i], ".") {
			return true
		}
	}
	return false
}
