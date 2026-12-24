package files

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// kitField is a one-line field of the kit that tells its text.
type kitField interface {
	Query() string
	Input() tui.InputFocus
	Paste(text string) bool
}

// yank gives such a field ctrl+y, which the kit does not have: it keeps what a
// key has deleted there.
type yank struct{ killed string }

var killKeys = []string{"ctrl+u", "ctrl+k", "ctrl+w", "alt+backspace", "alt+d", "alt+delete"}

// update passes msg to the field through update, and pastes for ctrl+y.
func (y *yank) update(f kitField, msg tea.KeyPressMsg, update func() bool) bool {
	if f.Input() != tui.InputText {
		return update()
	}
	key := msg.Keystroke()
	if key == "ctrl+y" {
		f.Paste(y.killed)
		return true
	}
	before := f.Query()
	handled := update()
	if gone := deleted(before, f.Query()); gone != "" && slices.Contains(killKeys, key) {
		y.killed = gone
	}
	return handled
}

// deleted is the piece that is in before and no longer in after, which lacks
// nothing else.
func deleted(before, after string) string {
	b, a := []rune(before), []rune(after)
	if len(a) >= len(b) {
		return ""
	}
	start := 0
	for start < len(a) && a[start] == b[start] {
		start++
	}
	return string(b[start : start+len(b)-len(a)])
}
