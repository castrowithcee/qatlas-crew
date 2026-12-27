package look

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"
)

// dim adds faint to the reversed buttons of the kit.
var dim = strings.NewReplacer("\x1b[7m", "\x1b[2;7m", "\x1b[1;7m", "\x1b[1;2;7m")

// Restyle dims the buttons in the status line of an editor or a text view of
// the kit like those of qcrew where the theme has no fill for them. The status
// line is the last one, and only one that targets says has actions.
func Restyle(view string, targets []tui.Target) string {
	last := strings.Count(view, "\n")
	if Current().Button.Attrs&uv.AttrFaint == 0 ||
		!slices.ContainsFunc(targets, func(t tui.Target) bool { return t.Rect.Y == last && t.Action != "" && t.Item == "" }) {
		return view
	}
	at := strings.LastIndexByte(view, '\n') + 1
	return view[:at] + dim.Replace(view[at:])
}

// Dimmed is Restyle for a view in which every reversed part is a button.
func Dimmed(view string) string {
	if Current().Button.Attrs&uv.AttrFaint == 0 {
		return view
	}
	return dim.Replace(view)
}
