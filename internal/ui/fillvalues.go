package ui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/secretfill"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The window that fills the empty places of a file.

const (
	fillWidth = 88
	fillWide  = 70 // the room from which a place takes one row
	fillGo    = "fill"
	fillOn    = "on:"
	fillKind  = "kind:"
	fillLen   = "len:"
)

type fillRow struct {
	field secretfill.Field
	on    bool
	opts  secretfill.Options
	value string
}

func (r *fillRow) make(source func(secretfill.Options) (string, error)) {
	o := r.opts
	if o.Format == secretfill.UUID {
		o.Length = 0
	}
	r.value, _ = source(o) // without randomness the row stays without a value
}

type fillWindow struct {
	partsWindow
	file string
	rows []*fillRow
	put  func(m *Model, values []string)
	lost func(m *Model) bool
}

// FillValues implements Host.
func (h areaHost) FillValues(file string, fields []secretfill.Field, put func(values []string) tea.Msg) {
	if h.gone() || len(fields) == 0 {
		return
	}
	m := h.m
	m.showFill(file, fields, func(_ *Model, values []string) { h.sending(put(values))(m) },
		func(*Model) bool { return h.gone() })
}

func (m *Model) showFill(file string, fields []secretfill.Field, put func(*Model, []string),
	lost func(*Model) bool) *fillWindow {
	w := &fillWindow{file: file, put: put, lost: lost}
	for _, f := range fields {
		r := &fillRow{field: f, on: f.Secret, opts: f.Suggest}
		r.make(m.side.newSecret)
		w.rows = append(w.rows, r)
	}
	w.partsWindow = partsWindow{of: w, focus: fillGo, main: fillGo}
	m.show(w)
	return w
}

func (w *fillWindow) marked() (n int) {
	for _, r := range w.rows {
		if r.on {
			n++
		}
	}
	return n
}

func (w *fillWindow) frame(*Model) popupWindow {
	n := w.marked()
	label := "Fill " + strconv.Itoa(n) + " values"
	if n == 1 {
		label = "Fill 1 value"
	}
	fill := windowChoice(fillGo, label, "Put a value into every marked place", w.focus)
	fill.main = true
	cancel := windowChoice(genCancel, "Cancel", "Close without filling", w.focus)
	cancel.cancel = true
	return popupWindow{title: "Fill values", aside: clean(w.file, false), width: fillWidth, fills: true,
		buttons: []windowButton{fill, cancel}}
}

func (w *fillWindow) build(m *Model, width int) partBuild {
	b := partBuild{m: m, focus: w.focus, width: width}
	b.text("Marked are names that look like a password or key. Click a kind or a length to change it.",
		look.Current().Quiet)
	b.y++
	for i, r := range w.rows {
		w.buildRow(&b, i, r, width >= fillWide)
	}
	return b
}

// buildRow is the box with the name, its line, kind and length and what it gets.
func (w *fillWindow) buildRow(b *partBuild, i int, r *fillRow, wide bool) {
	m, at := b.m, strconv.Itoa(i)
	mark := "□"
	if r.on {
		mark = "■"
	}
	nameRoom, lineAt, x := 28, 30, 39
	if !wide {
		nameRoom, x = max(b.width-12, 8), 2
		lineAt = nameRoom + 1
	}
	name := " " + mark + " " + m.method.Truncate(clean(r.field.Name, false), max(nameRoom-4, 1), "…") + " "
	button := look.Current().Button
	b.button(formChip{key: fillOn + at, label: name, style: button, act: func() { r.on = !r.on }}, 0,
		m.method.StringWidth(name))
	w.spanAt(b, lineAt, "line "+strconv.Itoa(r.field.Line), look.Current().Quiet)
	if !wide {
		b.y++
	}
	kind := " " + secretKinds[r.opts.Format] + " ▾ "
	b.button(formChip{key: fillKind + at, label: kind, style: button, act: func() {
		r.opts = secretfill.Options{Format: (r.opts.Format + 1) % 4}
		if r.opts.Format != secretfill.UUID {
			r.opts.Length = secretfill.DefaultLength
		}
		r.make(m.side.newSecret)
	}}, x, m.method.StringWidth(kind))
	x += 13
	if r.opts.Format != secretfill.UUID {
		length := " " + strconv.Itoa(r.opts.Length) + " ▾ "
		b.button(formChip{key: fillLen + at, label: length, style: button, act: func() {
			next := slices.IndexFunc(secretLengths, func(n int) bool { return n > r.opts.Length })
			r.opts.Length = secretLengths[max(next, 0)]
			r.make(m.side.newSecret)
		}}, x, m.method.StringWidth(length))
	}
	x += 8
	text, style := "stays as it is", look.Current().Quiet
	if r.on {
		text, style = r.value, look.Current().Accent
	}
	w.spanAt(b, x, m.method.Truncate(text, max(b.width-x, 1), "…"), style)
	b.y++
}

func (w *fillWindow) spanAt(b *partBuild, x int, text string, style uv.Style) {
	if x >= b.width {
		return
	}
	width := min(b.m.method.StringWidth(text), b.width-x)
	b.parts = append(b.parts, formPart{r: Rect{x, b.y, width, 1}, draw: func(c *canvas, r Rect) *tea.Cursor {
		c.line(r.X, r.Y, r.Width, span{strings.Clone(text), style})
		return nil
	}})
}

func (w *fillWindow) act(m *Model, key string) {
	switch key {
	case genCancel:
		w.cancel(m)
	case fillGo:
		if w.marked() == 0 {
			m.hintRefused("Mark a value first")
			return
		}
		values := make([]string, len(w.rows))
		for i, r := range w.rows {
			if r.on {
				values[i] = r.value
			}
		}
		m.closePopup()
		w.put(m, values)
	}
}

func (w *fillWindow) changed(*Model) {}

func (w *fillWindow) tip(key string) string {
	switch {
	case strings.HasPrefix(key, fillKind):
		return "Change the kind of this value"
	case strings.HasPrefix(key, fillLen):
		return "Change the length of this value"
	}
	return "Fill this place or leave it"
}

func (w *fillWindow) cancel(m *Model)    { m.closePopup() }
func (w *fillWindow) hint() string       { return "Nothing is saved yet" }
func (w *fillWindow) gone(m *Model) bool { return w.lost(m) }
