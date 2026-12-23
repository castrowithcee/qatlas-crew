package look

import (
	"regexp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// kitButton is a button as the editor and the text view of the kit draw it.
var kitButton = regexp.MustCompile(`(?:\x1b\[[0-9;]*m)*\[ ([^\[\]\x1b]*) \](?:\x1b\[0?m)?`)

// Restyle draws the buttons in the status line of an editor or a text view of
// the kit as buttons of qcrew, as wide as before so that targets still fit.
// The status line is the last one, and only one that targets says has actions.
func Restyle(view string, targets []tui.Target) string {
	last := strings.Count(view, "\n")
	if !slices.ContainsFunc(targets, func(t tui.Target) bool { return t.Rect.Y == last && t.Action != "" && t.Item == "" }) {
		return view
	}
	at := strings.LastIndexByte(view, '\n') + 1
	style := Current().Button
	return view[:at] + kitButton.ReplaceAllStringFunc(view[at:], func(found string) string {
		return " " + style.Styled(" "+kitButton.FindStringSubmatch(found)[1]+" ") + " "
	})
}
