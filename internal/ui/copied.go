// The hint after copying and after a refusal follows herdr (src/ui/status.rs,
// src/client/shell), Copyright herdr contributors, licensed under the Apache
// License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	copiedShown  = 2 * time.Second
	refusedShown = 3 * time.Second
	hintMost     = 3 // lines of a hint
	copiedText   = "Copied to clipboard"
)

// copyHint says for a while what was done with text: that it went to the
// clipboard, which can be switched off, or what text says.
type copyHint struct {
	shows bool
	n     int // counts hints, so that a late wait leaves a newer one alone
	text  string
	bad   bool // says why something did not work
}

func (h copyHint) said() string {
	if h.text == "" {
		return copiedText
	}
	return h.text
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
	h := copyHint{text: m.copySaid}
	m.copySaid = ""
	if on, _ := m.copiedSettings(); !on {
		return nil
	}
	return m.showHint(h, copiedShown)
}

// hintSay shows text for a while, whatever the settings say about copying.
func (m *Model) hintSay(text string) {
	m.later = append(m.later, m.showHint(copyHint{text: clean(text, false)}, copiedShown))
}

// hintRefused shows for a while why something did not work. text is untrusted.
func (m *Model) hintRefused(text string) {
	text = m.method.Truncate(clean(text, false), maxReason, "…")
	m.later = append(m.later, m.showHint(copyHint{text: text, bad: true}, refusedShown))
}

// refused rings and says why the server refused something, if why is not empty.
func (m *Model) refused(why string) {
	if why != "" {
		m.bell = true
		m.hintRefused("Not possible: " + why)
	}
}

func (m *Model) showHint(h copyHint, shown time.Duration) tea.Cmd {
	h.shows, h.n = true, m.hint.n+1
	m.hint, m.dirty = h, true
	return m.after(shown, func(time.Time) tea.Msg { return copiedMsg{h.n} })
}

// hintLines is the hint in lines beside its mark, in a box of at most width.
func (m *Model) hintLines(width int) []string {
	room := max(width-4, 1)
	lines := strings.Split(m.method.Wrap(m.hint.said(), room, ""), "\n")
	if len(lines) > hintMost {
		lines = lines[:hintMost]
		lines[hintMost-1] = m.method.Truncate(lines[hintMost-1], room-1, "") + "…"
	}
	return lines
}

// hintSize is the box of the hint at the upper left of area.
func (m *Model) hintSize(area Rect) Rect {
	lines, widest := m.hintLines(area.Width), 0
	for _, line := range lines {
		widest = max(widest, m.method.StringWidth(line))
	}
	return Rect{area.X, area.Y, min(widest+4, area.Width), len(lines) + 2}
}

// copiedBox returns where the hint shows in area. It moves away from its edge
// past what is said there already, and stays away if that leaves no room.
func (m *Model) copiedBox(area Rect, said []Rect) Rect {
	on, at := m.copiedSettings()
	if !m.hint.shows || m.hint.text == "" && !on || area.Width < 3 || area.Height < 3 {
		return Rect{}
	}
	r := m.hintSize(area)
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
	r = pastSaid(r, top, said)
	if r.Y < area.Y || r.Y+r.Height > area.Y+area.Height {
		return Rect{}
	}
	return r
}

// pastSaid moves r away from its edge, the top or the bottom, past what lies there already.
func pastSaid(r Rect, top bool, said []Rect) Rect {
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
	mark := uv.Style{Fg: look.Current().Idle}
	if m.hint.bad {
		mark.Fg = look.Current().Blocked
	}
	drawBox(c, r, mark)
	sign := "● "
	for i, line := range m.hintLines(area.Width) {
		c.line(r.X+1, r.Y+1+i, r.Width-2, span{sign, mark}, span{line, uv.Style{Attrs: uv.AttrBold}})
		sign = "  "
	}
	return r
}
