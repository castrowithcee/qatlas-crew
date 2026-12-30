package files

import (
	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// The wheel scrolls the list and leaves the mark, which may then be out of sight. A key that would act on it only
// brings it back.

// reveal shows the mark again where the wheel has taken it out of sight, and reports whether it did.
func (p *place) reveal() bool {
	_, hidden := p.browser.Act(keyReveal)
	return hidden
}

// onlyReveals reports that msg would act on a mark out of sight, which is then only brought back.
func (a *Area) onlyReveals(p *place, msg tea.KeyPressMsg) bool {
	if !p.browsing() || p.choosing() || p.browser.Input() == tui.InputText {
		return false
	}
	return a.actsOnMark(p, msg) && p.reveal()
}

// actsOnMark reports whether a key of Files, which the browser does not know, acts on the mark. With a selection,
// some keys act on that instead.
func (a *Area) actsOnMark(p *place, msg tea.KeyPressMsg) bool {
	switch {
	case msg.Keystroke() == keyPaste || a.isOp(msg, tui.ActionEdit) || a.isOp(msg, tui.ActionNew) ||
		a.isOp(msg, keyNewFolder) || a.isOp(msg, tui.ActionRename):
		return true
	case p.count() > 0:
		return false
	}
	return msg.Keystroke() == keyCopy || msg.String() == barMore || a.isOp(msg, tui.ActionDelete)
}
