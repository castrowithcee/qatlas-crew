package ui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const actOption = "option"

// dialogOptions is a choice of a dialog with one of its items taken. The arrows up and down and a click change it.
type dialogOptions struct {
	label string
	items []string
	at    int
}

// askOption gives d an input and a choice whose answer q.Picked gets.
func (d *dialog) askOption(h areaHost, q Question) {
	input := &renaming{Line: line.New(clean(q.Text, false))}
	d.input, d.options = input, &dialogOptions{label: q.OptionLabel, items: q.Options}
	d.picks[0] = func(m *Model) {
		h.sending(q.Picked(strings.TrimSpace(input.String()), d.options.at))(m)
	}
}

// rows are those the choice takes, with the blank one above.
func (o *dialogOptions) rows() int {
	if o == nil {
		return 0
	}
	return 2
}

func (o *dialogOptions) key(k tea.Key) bool {
	if o == nil {
		return false
	}
	switch k.Code {
	case tea.KeyUp, tea.KeyKpUp:
		o.at = (o.at + len(o.items) - 1) % len(o.items)
	case tea.KeyDown, tea.KeyKpDown:
		o.at = (o.at + 1) % len(o.items)
	default:
		return false
	}
	return true
}

func (o *dialogOptions) text(i int) string {
	mark := "○ "
	if i == o.at {
		mark = "● "
	}
	return mark + clean(o.items[i], false)
}

// spots are where the items are in the row at.
func (o *dialogOptions) spots(m *Model, at Rect) (out []Rect) {
	x := at.X + m.method.StringWidth(o.label) + 2
	for i := range o.items {
		w := m.method.StringWidth(o.text(i))
		out = append(out, Rect{x, at.Y, w, 1})
		x += w + 2
	}
	return out
}

func (o *dialogOptions) place(m *Model, at Rect, add func(Surface, target)) {
	if o == nil {
		return
	}
	for i, spot := range o.spots(m, at) {
		add(Surface{ID: actOption + ":" + strconv.Itoa(i), Rect: spot}, target{kind: onItem, action: actOption, row: i})
	}
}

func (o *dialogOptions) draw(m *Model, c *canvas, at Rect) {
	if o == nil {
		return
	}
	c.line(at.X, at.Y, at.Width, span{o.label, look.Current().Quiet})
	for i, spot := range o.spots(m, at) {
		style := look.Current().Quiet
		if i == o.at {
			style = look.Current().Accent
		}
		c.line(spot.X, spot.Y, spot.Width, span{o.text(i), style})
	}
}

func (o *dialogOptions) click(m *Model, i int, g Gesture) {
	if clicked(g) {
		o.at = i
		m.relayout()
	}
}
