package clipboard

import (
	"net/url"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// maxDropped bounds the text that is searched for paths.
const maxDropped = 256 << 10

// DroppedFiles returns what a terminal may have typed for files dropped on it: absolute paths of this machine, a list
// for each way to read text, the likeliest first. Terminals separate and quote paths in different ways, so only looking
// for the files tells which way is right. named is also true for paths that only another system can have. In WSL, wsl,
// the paths of Windows are translated.
func DroppedFiles(text string, wsl bool) (readings [][]string, named bool) {
	return droppedFiles(text, runtime.GOOS == "windows", wsl)
}

func droppedFiles(text string, windows, wsl bool) (readings [][]string, named bool) {
	if len(text) > maxDropped {
		return nil, false
	}
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
	for _, words := range [][]string{lines(text), shellWords(text), windowsWords(text)} {
		var paths []string
		all := len(words) > 0
		for _, word := range words {
			all = all && namesFile(word)
			if p := localPath(word, windows, wsl); p != "" {
				paths = append(paths, p)
			}
		}
		named = named || all
		if len(words) > 0 && len(paths) == len(words) {
			readings = append(readings, paths)
		}
	}
	return readings, named
}

func lines(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return r == '\n' })
}

// shellWords splits text as a POSIX shell does, nil if a quote does not end.
func shellWords(text string) (out []string) {
	var s shellSplit
	for _, r := range text {
		if s.quote == 0 && !s.escaped && strings.ContainsRune(" \n\t", r) {
			out = s.end(out)
			continue
		}
		s.take(r)
	}
	if s.quote != 0 || s.escaped {
		return nil
	}
	return s.end(out)
}

type shellSplit struct {
	word    strings.Builder
	begun   bool // also for an empty word in quotes
	quote   rune // that is open, or 0
	escaped bool
}

func (s *shellSplit) end(out []string) []string {
	if s.begun {
		out = append(out, s.word.String())
	}
	s.word.Reset()
	s.begun = false
	return out
}

func (s *shellSplit) take(r rune) {
	s.begun = true
	switch {
	case s.escaped:
		if s.quote == '"' && !strings.ContainsRune("$`\"\\", r) {
			s.word.WriteByte('\\')
		}
		s.word.WriteRune(r)
		s.escaped = false
	case r == '\\' && s.quote != '\'':
		s.escaped = true
	case s.quote != 0 && r == s.quote:
		s.quote = 0
	case s.quote == 0 && (r == '\'' || r == '"'):
		s.quote = r
	default:
		s.word.WriteRune(r)
	}
}

// windowsWords splits text where a backslash is part of a name and only double quotes hold a word together.
func windowsWords(text string) (out []string) {
	for i, part := range strings.Split(text, `"`) {
		switch {
		case i%2 == 0:
			out = append(out, strings.Fields(part)...)
		case part != "":
			out = append(out, part)
		}
	}
	if strings.Count(text, `"`)%2 != 0 {
		return nil
	}
	return out
}

func drivePath(p string) bool {
	return len(p) > 2 && p[1] == ':' && (p[2] == '\\' || p[2] == '/') && (p[0]|0x20 >= 'a' && p[0]|0x20 <= 'z')
}

// namesFile reports a path that is absolute on some system. A single name after a slash may be a command of an agent.
func namesFile(word string) bool {
	return drivePath(word) || strings.HasPrefix(word, `\\`) || strings.HasPrefix(word, "file://") ||
		strings.HasPrefix(word, "/") && strings.Contains(word[1:], "/")
}

// localPath is the path of this machine that word stands for, "" for none.
func localPath(word string, windows, wsl bool) string {
	if strings.HasPrefix(word, "file://") {
		u, err := url.Parse(word)
		if err != nil || u.Host != "" && u.Host != "localhost" {
			return ""
		}
		if word = u.Path; drivePath(strings.TrimPrefix(word, "/")) {
			word = word[1:]
		}
	}
	if windows {
		if !drivePath(word) && !strings.HasPrefix(word, `\\`) {
			return ""
		}
		return notRoot(filepath.Clean(word), filepath.Dir)
	}
	if wsl {
		word = fromWindows(word)
	}
	if !strings.HasPrefix(word, "/") {
		return ""
	}
	return notRoot(path.Clean(word), path.Dir)
}

// fromWindows is the path in WSL of a path of Windows, with the drives where WSL has them by default.
func fromWindows(p string) string {
	slashed := strings.ReplaceAll(p, `\`, "/")
	if drivePath(p) {
		return "/mnt/" + strings.ToLower(p[:1]) + slashed[2:]
	}
	for _, share := range []string{"//wsl.localhost/", "//wsl$/"} {
		if len(slashed) > len(share) && strings.EqualFold(slashed[:len(share)], share) {
			_, inside, _ := strings.Cut(slashed[len(share):], "/")
			return "/" + inside
		}
	}
	return p
}

// notRoot leaves out what has no name of its own.
func notRoot(p string, dir func(string) string) string {
	if dir(p) == p {
		return ""
	}
	return p
}
