// The hint after copying follows herdr (src/ui/status.rs, src/client/shell),
// Copyright herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package ui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/config"
)

const (
	copiedShown = 2 * time.Second
	copiedText  = "Copied to clipboard"
)

var copiedColor = ansi.Green

// copyHint says for a while that text went to the clipboard.
type copyHint struct {
	shows bool
	n     int // counts hints, so that a late wait leaves a newer one alone
}

type copiedMsg struct{ n int }

func (c copiedMsg) fire(m *Model) {
	if c.n == m.hint.n && m.hint.shows {
		m.hint.shows, m.dirty = false, true
	}
}

func (m *Model) copiedSettings() (on bool, at config.Position) {
	set := config.Default().Notify
	if m.side.Alerts != nil {
		set = m.side.Alerts.Settings()
	}
	return set.Copied, set.CopiedPosition
}

// hintCopied starts the hint, or its time anew, and returns the wait for its
// end, nil if it is switched off.
func (m *Model) hintCopied() tea.Cmd {
	if on, _ := m.copiedSettings(); !on {
		return nil
	}
	n := m.hint.n + 1
	m.hint, m.dirty = copyHint{true, n}, true
	return m.after(copiedShown, func(time.Time) tea.Msg { return copiedMsg{n} })
}

// copiedBox returns where the hint shows in area. It moves away from its edge
// past what is said there already, and stays away if that leaves no room.
func (m *Model) copiedBox(area Rect, said []Rect) Rect {
	on, at := m.copiedSettings()
	if !m.hint.shows || !on || area.Width < 3 || area.Height < 3 {
		return Rect{}
	}
	r := Rect{area.X, area.Y, min(m.method.StringWidth(copiedText)+4, area.Width), 3}
	switch {
	case strings.HasSuffix(string(at), "center"):
		r.X += (area.Width - r.Width) / 2
	case strings.HasSuffix(string(at), "right"):
		r.X += area.Width - r.Width
	}
	top := strings.HasPrefix(string(at), "top")
	if !top {
		r.Y += area.Height - r.Height
	}
	for range said { // passing one may lead to another
		for _, s := range said {
			switch {
			case !overlap(r, s):
			case top:
				r.Y = s.Y + s.Height
			default:
				r.Y = s.Y - r.Height
			}
		}
	}
	if r.Y < area.Y || r.Y+r.Height > area.Y+area.Height {
		return Rect{}
	}
	return r
}

func overlap(a, b Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

// drawCopied draws the hint, if it shows, and returns where it is. It is no
// surface, so the mouse reaches what lies below.
func (m *Model) drawCopied(c *canvas, area Rect, said []Rect) Rect {
	r := m.copiedBox(area, said)
	if r.Height == 0 {
		return r
	}
	c.ClearArea(uv.Rect(r.X, r.Y, r.Width, r.Height))
	drawBox(c, r, uv.Style{Fg: copiedColor})
	c.line(r.X+1, r.Y+1, r.Width-2, span{"● ", uv.Style{Fg: copiedColor}}, span{copiedText, uv.Style{Attrs: uv.AttrBold}})
	return r
}
