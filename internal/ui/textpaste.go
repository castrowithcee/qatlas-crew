package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// textReadLimit is how long input waits for a clipboard that does not answer.
const textReadLimit = 4 * time.Second

// textPaste is how the key that pastes gets its text where the terminal passes
// it on instead of pasting.
type textPaste struct {
	read    func() string   // from the clipboard of this machine
	copied  string          // what was copied last here, for where there is none
	writing <-chan struct{} // closed once the last copy is on the clipboard, nil without one
	reading bool
	waiting []tea.Msg // input that belongs behind the paste
}

type textRead struct {
	text string
	to   any
}

// areaIn is an area with the space it shows, which can change on its own.
type areaIn struct {
	area  Area
	space state.ID
}

// typesInto is what has the keyboard besides the panes, nil if nothing has.
func (m *Model) typesInto() any {
	switch {
	case m.pop != nil:
		return m.pop
	case m.picker != nil:
		return m.picker
	case m.rename != nil:
		return m.rename
	case m.mode.kind != noMode:
		return m.mode.kind
	case m.areaHasKeys():
		return areaIn{m.shownArea(), m.areaSpace().ID}
	}
	if w := m.prompt(); w != nil {
		return w
	}
	return nil
}

// pasteKey pastes the clipboard into what has the keyboard.
func (m *Model) pasteKey() {
	to, texts := m.typesInto(), &m.texts
	if to == nil || texts.reading {
		return
	}
	texts.reading = true
	writing := texts.writing
	m.later = append(m.later, func() tea.Msg {
		got := make(chan string, 1)
		go func() {
			if writing != nil {
				<-writing
			}
			got <- texts.read()
		}()
		select {
		case text := <-got:
			return textRead{text, to}
		case <-time.After(textReadLimit):
			return textRead{"", to}
		}
	})
}

// waitsForPaste holds back input while the clipboard is read.
func (m *Model) waitsForPaste(msg tea.Msg) bool {
	if !m.texts.reading {
		return false
	}
	switch msg.(type) {
	case tea.KeyPressMsg, tea.KeyReleaseMsg, tea.PasteMsg, tea.MouseMsg, consoleKey:
		m.texts.waiting = append(m.texts.waiting, msg)
		return true
	}
	return false
}

func (r textRead) fire(m *Model) {
	text, waiting := r.text, m.texts.waiting
	m.texts.reading, m.texts.waiting = false, nil
	if text == "" {
		text = m.texts.copied
	}
	if m.typesInto() == r.to {
		if w, ok := r.to.(*promptWindow); ok && w.lasting() && text == "" {
			m.pasteInAgent() // which may take an image
		} else if text != "" {
			m.paste(text)
		}
	}
	for _, msg := range waiting {
		if !m.waitsForPaste(msg) { // one of them may paste again
			m.take(msg)
		}
	}
}
