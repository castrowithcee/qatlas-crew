package git

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// noFilters are the settings that switch off every text filter the configuration names. An empty command is none.
func noFilters(ctx context.Context, dir string) ([]string, error) {
	c, err := readConfig(ctx, dir)
	return c.noFilters, err
}

// config is what one run of git told about the configuration of a repository.
type config struct {
	noFilters []string
	// files are those it was read from and those it includes, and lost says that one of these cannot be told.
	files []string
	lost  bool
}

func readConfig(ctx context.Context, dir string) (config, error) {
	out, err := run(ctx, dir, nil, "config", "--null", "--show-origin", "--list")
	if err != nil {
		return config{}, err
	}
	var c config
	seen := map[string]bool{}
	// Records come in pairs: where it is from, then the key, a line break and the value.
	records := strings.Split(out, "\x00")
	for i := 0; i+1 < len(records); i += 2 {
		file, fromFile := strings.CutPrefix(records[i], "file:")
		if fromFile {
			file = from(dir, file)
			c.files = append(c.files, file)
		}
		key, value, _ := strings.Cut(records[i+1], "\n")
		if key == "include.path" || strings.HasPrefix(key, "includeif.") && strings.HasSuffix(key, ".path") {
			c.include(value, file)
		}
		name, ok := strings.CutPrefix(key, "filter.")
		end := strings.LastIndexByte(name, '.')
		if !ok || end < 0 || seen[name[:end]] {
			continue
		}
		name = name[:end]
		seen[name] = true
		if strings.Contains(name, "=") {
			// -c ends the key at the first "=", so this filter could not be switched off.
			return config{}, &Error{Text: fmt.Sprintf("the name of the text filter %q is not supported", name)}
		}
		for _, off := range []string{".clean=", ".smudge=", ".process=", ".required=false"} {
			c.noFilters = append(c.noFilters, "filter."+name+off)
		}
	}
	slices.Sort(c.files)
	c.files = slices.Compact(c.files)
	return c, nil
}

// include notes the file that file includes as path, also one that is not there or whose condition does not hold.
func (c *config) include(path, file string) {
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		home, err := homeDir()
		c.lost = c.lost || err != nil
		path = filepath.Join(home, rest)
	}
	switch {
	case path == "" || strings.HasPrefix(path, "~") || strings.HasPrefix(path, "%("):
		c.lost = true
	case filepath.IsAbs(filepath.FromSlash(path)):
		c.files = append(c.files, filepath.FromSlash(path))
	case file == "":
		c.lost = true
	default:
		c.files = append(c.files, from(filepath.Dir(file), path))
	}
}

// homeDir is the home folder as git looks for it.
func homeDir() (string, error) {
	if home := os.Getenv("HOME"); home != "" {
		return home, nil
	}
	return os.UserHomeDir()
}

// keepSettings is how long the settings of a repository are kept at most. It covers what no stamp sees, such as the
// configuration of the system.
const keepSettings = 30 * time.Second

// configCache keeps the configuration of one working tree while the files it was read from stay as they are.
type configCache struct {
	last config
	seen string // stamp of the files last was read from, empty to ask again
	at   time.Time
}

func (c *configCache) noFilters(ctx context.Context, root string) ([]string, error) {
	stamp, ok := configStamp(root, c.last.files)
	if ok && stamp == c.seen && time.Since(c.at) < keepSettings {
		return c.last.noFilters, nil
	}
	now, err := readConfig(ctx, root)
	if err != nil {
		return nil, err
	}
	c.seen = ""
	if ok && !now.lost && slices.Equal(now.files, c.last.files) { // else the stamp lacks a new one
		c.seen = stamp
	}
	c.last, c.at = now, time.Now()
	return now.noFilters, nil
}

// configStamp holds what is in the files that decide the configuration of the working tree root: HEAD, on which a
// condition may depend, those of the repository, the usual global ones and more. ok is false if it cannot be told.
func configStamp(root string, more []string) (stamp string, ok bool) {
	own, common := gitDirs(root)
	home, err := homeDir()
	if own == "" || err != nil {
		return "", false
	}
	xdg := os.Getenv("XDG_CONFIG_HOME")
	if xdg == "" {
		xdg = filepath.Join(home, ".config")
	}
	paths := append([]string{
		filepath.Join(own, "HEAD"), filepath.Join(common, "config"), filepath.Join(own, "config.worktree"),
		filepath.Join(home, ".gitconfig"), filepath.Join(xdg, "git", "config"), os.Getenv("GIT_CONFIG_GLOBAL"),
	}, more...)
	var b strings.Builder
	for _, path := range paths {
		if path == "" || path == os.DevNull {
			continue
		}
		info, err := os.Stat(path)
		var data []byte
		if err == nil && info.Mode().IsRegular() { // a pipe would block
			data, err = os.ReadFile(path)
		} else if err == nil {
			return "", false
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", false
		}
		fmt.Fprintf(&b, "%q %t %q\n", path, err == nil, data)
	}
	return b.String(), true
}
