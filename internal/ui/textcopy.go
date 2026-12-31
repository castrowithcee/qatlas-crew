package ui

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

type (
	textScrollMsg struct{}
	textUnmarkMsg struct {
		of   TextSelecter
		text string
	}
)

func (textScrollMsg) fire(m *Model) {
	m.textTicking = false
	if s := m.textSelecter(); s != nil && s.EdgeHeld() {
		s.Autoscroll()
		m.relayout()
	}
}

func (u textUnmarkMsg) fire(m *Model) {
	if u.of.SelectedText() == u.text {
		u.of.ClearSelection()
		m.dirty = true
	}
}

// textSelecter is what has a selection of its own now: the window, else the area with the keys. It is nil for none.
func (m *Model) textSelecter() TextSelecter {
	if m.pop != nil {
		s, _ := m.pop.(TextSelecter)
		return s
	}
	if a := m.activeArea(); a != nil {
		s, _ := a.Area.(TextSelecter)
		return s
	}
	return nil
}

// scrollText starts the wait for the next row of a drag held at an edge, nil if there is none to start.
func (m *Model) scrollText() []tea.Cmd {
	if s := m.textSelecter(); s == nil || m.textTicking || !s.EdgeHeld() {
		return nil
	}
	m.textTicking = true
	return []tea.Cmd{m.after(autoscrollInterval, func(time.Time) tea.Msg { return textScrollMsg{} })}
}

// clearTexts drops the selections of the window and the areas.
func (m *Model) clearTexts() {
	all := []any{m.pop}
	for _, a := range slices.Concat(m.areas.tabs, m.files.all()) {
		all = append(all, a.Area)
	}
	for _, of := range all {
		if s, ok := of.(TextSelecter); ok {
			s.ClearSelection()
			m.dirty = true
		}
	}
}

// copyOnRelease copies what the gesture just selected in of, as letting go does in a pane.
func (m *Model) copyOnRelease(of any, g Gesture) {
	s, ok := of.(TextSelecter)
	if !ok || g.Button != Left || g.Kind != DragEnd && g.Kind != DoubleClick || !m.mouseSettings().CopyOnSelect {
		return
	}
	text := s.SelectedText()
	if text == "" {
		return
	}
	m.clip = text
	if g.Kind == DragEnd {
		s.ClearSelection()
		return
	}
	m.later = append(m.later, m.after(wordHighlight, func(time.Time) tea.Msg { return textUnmarkMsg{s, text} }))
}

// copyKeptText copies the selection kept in a window or in the area with the keys, on ctrl+c or cmd+c, and reports
// whether there was one. It stays.
func (m *Model) copyKeptText(k tea.Key) bool {
	if !copyKey(k) || m.pop == nil && (!m.areaHasKeys() || slices.Contains([]bool{m.float != nil,
		m.picker != nil, m.rename != nil, m.mode.kind != noMode}, true)) {
		return false
	}
	s := m.textSelecter()
	if s == nil || s.SelectedText() == "" {
		return false
	}
	m.clip = s.SelectedText()
	return true
}

func copyKey(k tea.Key) bool {
	return (k.Code == 'c' || k.Code == 'C') && (k.Mod == tea.ModCtrl || k.Mod == tea.ModSuper)
}

// markText draws the selected text of a window.
func markText(c *canvas, marked []Rect) {
	for _, r := range marked {
		for x := r.X; x < r.X+r.Width; x++ {
			if cell := c.CellAt(x, r.Y); cell != nil && cell.Width > 0 {
				lit := *cell
				lit.Style = look.Current().Selected
				c.Buffer.SetCell(x, r.Y, &lit)
			}
		}
	}
}
