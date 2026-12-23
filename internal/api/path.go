package api

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// MethodPathOf asks for the full path of something on the server's machine.
const MethodPathOf = "path.of" // PathAt, FullPath

// PathAt names a file or folder: Path below the folder of Pane if that is set,
// else below the folder FilesAt starts in. Without Path it is the folder itself.
type PathAt struct {
	FilesAt
	Pane state.ID `json:"pane,omitempty"`
}

// FullPath is an absolute path of the server's machine. It is untrusted.
type FullPath struct {
	Path string `json:"path"`
}

// PlainPath reports that a path may go to the clipboard or into a pane: it is
// text without control characters and line breaks, which could act as keys.
func PlainPath(path string) bool {
	return path != "" && utf8.ValidString(path) && !strings.ContainsFunc(path, func(r rune) bool {
		return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || r == utf8.RuneError
	})
}
