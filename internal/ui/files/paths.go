package files

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// Paths are those of the machine of the tab, whose system need not be the one the client runs on.

// absPath is an absolute path in its parts. top is the root of the file system or of a drive and ends with a separator.
type absPath struct {
	top   string
	names []string
}

// windows reports that the machine of the area is one.
func (a *Area) windows() bool { return a.client.ServerOS() == "windows" }

func (a *Area) separator() string {
	if a.windows() {
		return `\`
	}
	return "/"
}

func (a *Area) separators() string {
	if a.windows() {
		return `/\`
	}
	return "/"
}

// parsePath takes an absolute path, or one that starts with ~ if home is known. It reports false for any other.
func (a *Area) parsePath(text, home string) (absPath, bool) {
	seps := a.separators()
	if rest, ok := strings.CutPrefix(text, "~"); ok && (rest == "" || strings.IndexByte(seps, rest[0]) >= 0) {
		if home == "" {
			return absPath{}, false
		}
		text = home + rest
	}
	top, rest := a.topOf(text)
	if top == "" {
		return absPath{}, false
	}
	out := absPath{top: top}
	for _, name := range strings.FieldsFunc(rest, func(r rune) bool { return strings.ContainsRune(seps, r) }) {
		switch name {
		case ".":
		case "..":
			out.names = out.names[:max(len(out.names)-1, 0)]
		default:
			out.names = append(out.names, name)
		}
	}
	return out, true
}

// topOf splits off the root: "/", on Windows a drive or a share. "/" alone stands there for the list of drives.
func (a *Area) topOf(text string) (top, rest string) {
	if !a.windows() {
		if rest, ok := strings.CutPrefix(text, "/"); ok {
			return "/", rest
		}
		return "", ""
	}
	switch {
	case text == "/" || text == `\`:
		return api.DirDrives, ""
	case len(text) >= 2 && text[1] == ':' && (len(text) == 2 || strings.IndexByte(`/\`, text[2]) >= 0):
		return strings.ToUpper(text[:1]) + `:\`, text[2:]
	case len(text) > 2 && strings.Trim(text[:2], `/\`) == "":
		share := strings.FieldsFunc(text, func(r rune) bool { return r == '/' || r == '\\' })
		if len(share) >= 2 {
			return `\\` + share[0] + `\` + share[1] + `\`, strings.Join(share[2:], `\`)
		}
	}
	return "", ""
}

// upTo is the path with its first n names.
func (a *Area) upTo(p absPath, n int) string {
	if n == 0 {
		return p.top
	}
	return strings.TrimRight(p.top, a.separators()) + a.separator() + strings.Join(p.names[:n], a.separator())
}

// fullOf is the whole path of a folder of the window.
func (a *Area) fullOf(at api.FilesAt) string {
	names := partsOf(at.Path)
	if len(names) == 0 {
		return at.Root
	}
	all := absPath{at.Root, slices.Clone(names)}
	return a.upTo(all, len(names))
}
