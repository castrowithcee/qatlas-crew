package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// copiedPath is what was copied last and where. A path means nothing on another
// machine, so it does not go into a pane there unnoticed.
type copiedPath struct {
	text, machine, name string
	path                bool // it was copied as a path
	known               bool // where it is from, before noteCopied
}

// noteCopied remembers where the text for the clipboard is from.
func (m *Model) noteCopied(text string) {
	was, from := m.machine.setup.copied, m.facing()
	now := copiedPath{text: strings.TrimSpace(text), machine: from.ID, name: machineName(from), path: was.path && was.text == text}
	if was.known && was.text == text {
		now.machine, now.name = was.machine, was.name
	}
	m.machine.setup.copied = now
	m.texts.program.outdatedBy(text)
}

// pathLike reports a text that is a path alone, as terminals paste files that are
// dropped on them, also in quotes. A single word after a slash may be a command of
// an agent.
func pathLike(text string) bool {
	text = strings.TrimLeft(strings.TrimSpace(text), `'"`)
	if text == "" || strings.ContainsAny(text, "\r\n") {
		return false
	}
	if len(text) > 2 && text[1] == ':' && (text[2] == '\\' || text[2] == '/') {
		return true
	}
	return strings.HasPrefix(text, "~/") || strings.HasPrefix(text, `\\`) || strings.HasPrefix(text, "file://") ||
		text[0] == '/' && strings.Contains(text[1:], "/")
}

// intoPane reports that a paste goes to a program now, or to the text for one.
func (m *Model) intoPane() bool {
	return m.pop == nil && (m.float != nil || m.picker == nil && m.mode.kind == noMode && m.rename == nil && !m.areaHasKeys())
}

// askForeign asks before a path from another machine goes into a pane, and
// reports whether it did. Where it cannot tell where a path is from, as with a
// dropped file, it says on which machine it arrived.
func (m *Model) askForeign(text string) bool {
	from, now := m.machine.setup.copied, m.machine.now
	known := from.text != "" && from.text == strings.TrimSpace(text)
	switch {
	case !m.grouped() || m.away() || !pathLike(text) && !(known && from.path):
		return false
	case known && from.machine == now.ID:
		return false
	case !known:
		if now.Target != "" && m.intoPane() {
			m.hintSay("Path pasted on " + machineName(now))
		}
		return false
	case !m.intoPane():
		if !m.meansFiles(text) {
			m.hintSay("This path is from " + from.name)
		}
		return false
	}
	m.show(&dialog{
		title:   "Path from another machine",
		lines:   []string{clean(from.text, false), "It is from " + from.name + ", and this pane is on " + machineName(now) + "."},
		buttons: []string{"Insert", "Cancel"}, at: 1,
		lost:   func(m *Model) bool { return m.machine.now.ID != now.ID },
		accept: func(m *Model) { m.pasteHere(text) },
	})
	return true
}

// pasteHere gives a paste to whoever has the keyboard.
func (m *Model) pasteHere(text string) {
	switch {
	case m.pop != nil:
		m.pop.paste(m, text)
		return
	case m.cutOff():
		return
	case m.float != nil:
		m.floatPaste(text)
		return
	case m.picker != nil:
		m.pickerPaste(text)
		return
	case m.mode.kind != noMode:
		m.modePaste(text)
		return
	case m.rename != nil:
		m.rename.Insert(text)
		m.relayout()
		return
	case m.areaHasKeys():
		m.ordered(func() { m.toArea(tea.PasteMsg{Content: text}) })
		return
	}
	m.client.Ordered(func() {
		if w := m.prompt(); w != nil && !(w.lasting() && text == "") { // an empty paste can stand for an image
			m.promptPaste(w, text)
			return
		}
		m.toFocused(func(id state.ID) { m.pasteInto(id, text) })
	})
}
