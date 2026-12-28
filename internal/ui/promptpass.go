package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/config"
)

// lasting reports the line that stays under its agent, not a larger layout it has changed to.
func (w *promptWindow) lasting() bool { return w.stays && w.as == config.PromptLine }

// empty reports a line that stays and has no text, so that most keys mean nothing to it.
func (w *promptWindow) empty() bool {
	return w.lasting() && !searching(w.editor) && w.blank()
}

// promptKeyOf gives a key to a window or, where a line that stays has no use for it, to its agent.
func (m *Model) promptKeyOf(w *promptWindow, k hostKey, name string) {
	held := m.stillHeld(k)
	m.swallowed[k.Code] = true
	if !w.stays {
		m.promptKeyPress(w, k.Key)
		return
	}
	switch {
	case name != "" && name == m.promptKey():
		if !held {
			m.leaveLine(w)
		}
	case held && m.leaseOf(k.Code) >= 0: // the agent got its press
		m.passKey(k)
	case held && w.sentWith(k.Key):
	case !held && m.promptImage(w, k, name):
	case !held && w.leaves(k.Key, name) && !m.lineUndo(w, k.Key, name):
		if !m.directKey(k.Key, name) {
			m.passKey(k)
		}
	default:
		m.promptKeyPress(w, k.Key)
	}
}

// leaveLine is what the key of the prompt editor does in the window: it lets the user answer an agent that asks, and changes
// the layout otherwise.
func (m *Model) leaveLine(w *promptWindow) {
	if m.asked(w) {
		m.giveKeys(w)
		return
	}
	m.goToPrompt(w, true)
}

// sentWith reports a held enter that has sent the text, so that its repeats are nobody's. ctrl may be up by then.
func (w *promptWindow) sentWith(k tea.Key) bool {
	return isEnter(k) && (k.Mod != 0 || w.writing || w.blank())
}

func isEnter(k tea.Key) bool { return k.Code == tea.KeyEnter || k.Code == tea.KeyKpEnter }

func (m *Model) passKey(k hostKey) {
	delete(m.swallowed, k.Code)
	m.sendKey(k, false)
}

// leaves reports a key that a line that stays leaves to its agent: what interrupts it always, and without text all but
// what writes, pastes or deletes.
func (w *promptWindow) leaves(k tea.Key, name string) bool {
	if !w.lasting() || searching(w.editor) {
		return false
	}
	switch {
	case k.Code == tea.KeyEscape && k.Mod == 0:
		return true
	case name == "ctrl+c":
		return !w.editor.Selected()
	case k.Text != "" && k.Mod&^tea.ModShift == 0, name == "ctrl+v":
		return false
	case k.Code == tea.KeyBackspace, k.Code == tea.KeyDelete:
		return false // held to delete the text, it would go on in the field of the agent
	}
	return w.empty()
}

// lineUndo brings back a text that was deleted from the line. Without one the key is the agent's.
func (m *Model) lineUndo(w *promptWindow, k tea.Key, name string) bool {
	if name != "ctrl+z" && name != "ctrl+y" && name != "ctrl+shift+z" {
		return false
	}
	res, _ := w.editor.Update(tea.KeyPressMsg(k))
	if !res.Changed {
		return false
	}
	m.promptResult(w, res)
	m.dirty = true
	return true
}

// promptImage takes the key that pastes an image into a session on another machine. Without one on the clipboard it
// pastes text into the line.
func (m *Model) promptImage(w *promptWindow, k hostKey, name string) bool {
	if !w.lasting() || m.side.ImagePasteKey == nil || name != m.side.ImagePasteKey() || !m.sendsImages() {
		return false
	}
	m.readImage(imageRead{pane: w.pane, key: k.Code, otherwise: func() { m.promptKeyPress(w, k.Key) }}, m.image.read)
	return true
}

// pasteInAgent presses ctrl+v in the focused agent, which may take an image that the clipboard holds instead of text.
func (m *Model) pasteInAgent() {
	k := hostKey{Key: tea.Key{Code: 'v', Mod: tea.ModCtrl}}
	m.sendKey(k, false)
	m.sendKey(k, true)
}
