package ui

import (
	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// formMessage is what a form or a window says about one of its parts, or about none of them. Its zero value says
// nothing.
type formMessage struct {
	level look.Level
	text  string
}

// messageRow is one drawn row of a message.
type messageRow struct {
	level      look.Level
	lead, text string
}

// messageRows wraps the texts of one message to width cells, each starting on a row of its own.
func (m *Model) messageRows(level look.Level, width int, texts ...string) (out []messageRow) {
	styles := m.iconStyles()
	room := max(width-m.method.StringWidth(level.Lead(styles, true)), 1)
	for _, text := range texts {
		if text == "" {
			continue
		}
		for _, line := range wrapped(m, clean(text, false), room) {
			out = append(out, messageRow{level, level.Lead(styles, len(out) == 0), line})
		}
	}
	return out
}

func (m *Model) drawMessageRow(c *canvas, x, y, width int, row messageRow) {
	lead := m.method.StringWidth(row.lead)
	c.line(x, y, width, span{row.lead, row.level.Style()}, span{row.text, uv.Style{}})
	m.markIcons(c, Rect{x, y, min(lead, width), 1}, row.level.Icon())
}

// message adds the rows of a message below what was added last and keeps them in sight with the part key.
func (b *partBuild) message(key string, msg formMessage) {
	rows := b.m.messageRows(msg.level, b.width, msg.text)
	for _, row := range rows {
		m := b.m
		b.parts = append(b.parts, formPart{r: Rect{0, b.y, b.width, 1}, draw: func(c *canvas, r Rect) *tea.Cursor {
			m.drawMessageRow(c, r.X, r.Y, r.Width, row)
			return nil
		}})
		b.y++
	}
	for i := range b.parts {
		if p := &b.parts[i]; key != "" && p.key == key && len(rows) > 0 {
			p.below = b.y - p.r.Y - p.r.Height
		}
	}
}
