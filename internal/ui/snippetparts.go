package ui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-kit/snippets"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The content of the form of a snippet, from the top: what it shows and what
// of it can be used.

const (
	varNameMost  = 16
	varWideLeast = 64 // columns from which the fields of a value stand side by side
)

type formBuild struct {
	partBuild
	f    *snippetForm
	view int // rows of the view
}

func (f *snippetForm) build(m *Model, width int, own bool, view int) formBuild {
	b := formBuild{partBuild: partBuild{m: m, focus: f.focus, width: width}, f: f, view: view}
	if own {
		for _, line := range wrapped(m, f.ownNote(), width) {
			b.line(span{line, look.Current().Quiet})
		}
		b.y++
	}
	b.label("Name")
	b.input(partName, &f.name, 0, width, fieldRows, "")
	b.y += fieldRows
	b.messages(partName)
	b.source()
	b.kind()
	b.fileField()
	b.text()
	b.lost()
	b.argsField()
	b.vars()
	b.tags()
	b.systems()
	b.shells()
	return b
}

// source is where the snippet is saved, to be chosen if there are several.
func (b *formBuild) source() {
	f := b.f
	into := f.book.targets()
	// A script cannot be moved, as the references to it would stay behind.
	if f.replace != "" || f.old != nil && f.old.script() || !slices.Contains(into, f.in) {
		into = []string{f.in}
	}
	label := "Source"
	if f.in != ownSource {
		label += ", everyone who uses " + clean(f.book.label(f.in), false) + " gets it"
	}
	b.label(label)
	if len(into) < 2 {
		b.line(span{text: clean(f.book.label(f.in), false)})
		b.y++
		return
	}
	var chips []formChip
	for _, name := range into {
		chips = append(chips, pick("in:"+name, clean(f.book.label(name), false), f.in == name, func() { f.in = name }))
	}
	b.chips(chips)
	b.y++
}

func (b *formBuild) kind() {
	f := b.f
	b.label("Kind")
	var chips []formChip
	for _, k := range f.kinds() {
		chips = append(chips, pick("kind:"+k[0], k[1], f.kind == k[0], func() { f.setKind(k[0]) }))
	}
	b.chips(chips)
	b.y++
}

// text is the field of the command or text, with the button of the large one.
func (b *formBuild) text() {
	f, m := b.f, b.m
	label, large := "Command", "Large editor"
	switch f.kind {
	case snippets.KindText:
		label = "Text"
	case kindScript:
		label = "Script"
	}
	if f.big {
		large = "Smaller"
	}
	b.parts = append(b.parts, formPart{r: Rect{0, b.y, len(label), 1}, draw: func(c *canvas, r Rect) *tea.Cursor {
		c.line(r.X, r.Y, r.Width, span{label, look.Current().Quiet})
		return nil
	}})
	width := m.method.StringWidth(large)
	b.button(formChip{key: "large", label: large, style: look.Current().Accent, act: func() { f.big = !f.big }},
		max(b.width-width, 0), width)
	b.y++
	rows := min(f.textRows(m, b.width), snippetRowsMost)
	if f.big {
		rows = b.view - 2
	}
	// On a low screen the whole field and its message stay in sight.
	said := 0
	for _, msg := range f.messagesAt(partText) {
		said += len(m.messageRows(msg.level, b.width, msg.text))
	}
	rows = max(min(rows, b.view-2-said), 1)
	b.parts = append(b.parts, formPart{key: partText, r: Rect{0, b.y, b.width, rows}, draw: f.drawText})
	b.y += rows
	below := look.Current().Quiet
	if f.focus == partText {
		below = uv.Style{Fg: look.Current().Accent.Fg}
	}
	b.line(span{strings.Repeat("▔", b.width), below})
	b.messages(partText)
}

func (f *snippetForm) drawText(c *canvas, r Rect) *tea.Cursor {
	lines, _ := f.textView(r)
	drawStyled(c, r, strings.Join(lines, "\n"))
	fill := look.Current().Field.Bg
	for y := r.Y; y < r.Y+r.Height; y++ {
		for x := r.X; x < r.X+r.Width; x++ {
			if cell := c.CellAt(x, y); cell != nil && cell.Style.Bg == nil && fill != nil {
				filled := *cell
				filled.Style.Bg = fill
				c.Buffer.SetCell(x, y, &filled)
			}
		}
	}
	return nil
}

// vars are the fields about each {{name}} of the text.
func (b *formBuild) vars() {
	f := b.f
	names := placeholderNames(f.asked())
	if len(names) == 0 {
		b.label("{{name}} asks for a value when you use it")
		b.y++
		return
	}
	if b.width < varWideLeast {
		b.label("Asks for")
		for _, name := range names {
			b.varNarrow(name, f.vars[name])
		}
		return
	}
	column := len("Asks for")
	for _, name := range names {
		column = max(column, min(len(name), varNameMost))
	}
	rest := b.width - column - 3
	widths := []int{rest * 2 / 5, rest / 4}
	widths = append(widths, rest-widths[0]-widths[1])
	quiet := look.Current().Quiet
	heads := []span{{b.m.pad("Asks for", column), quiet}}
	for i, head := range []string{"Comment or example", "Default", "Choices (a, b)"} {
		heads = append(heads, span{" " + b.m.pad(b.m.method.Truncate(head, widths[i], "…"), widths[i]), quiet})
	}
	b.line(heads...)
	for _, name := range names {
		b.varRow(name, f.vars[name], column, widths)
	}
	b.y++
}

func (b *formBuild) varName(name string, width int) {
	text := b.m.method.Truncate(name, width, "…")
	style := look.Current().Accent
	style.Attrs |= uv.AttrBold
	b.parts = append(b.parts, formPart{r: Rect{0, b.y, width, 1}, draw: func(c *canvas, r Rect) *tea.Cursor {
		c.line(r.X, r.Y, r.Width, span{text, style})
		return nil
	}})
}

func varFields(v *snippetVar) []*renaming { return []*renaming{&v.comment, &v.preset, &v.choices} }

func varKey(name string, i int) string { return "var:" + name + ":" + strconv.Itoa(i) }

func (b *formBuild) varRow(name string, v *snippetVar, column int, widths []int) {
	b.varName(name, column)
	x := column + 1
	for i, in := range varFields(v) {
		b.input(varKey(name, i), in, x, widths[i], 1, "")
		x += widths[i] + 1
	}
	b.y++
}

func (b *formBuild) varNarrow(name string, v *snippetVar) {
	b.varName(name, b.width)
	b.y++
	hints := []string{"Comment or example", "Default", "Choices (a, b)"}
	for i, in := range varFields(v) {
		b.input(varKey(name, i), in, 0, b.width, 1, hints[i])
		b.y++
	}
	b.y++
}

// tags are the chips, the field for the next one and what the collection has.
func (b *formBuild) tags() {
	f, m := b.f, b.m
	b.label("Tags")
	x := 0
	for i, tag := range f.tags {
		text := " " + m.method.Truncate(clean(tag, false), max(b.width-5, 1), "…")
		width := m.method.StringWidth(text)
		if x > 0 && x+width+3 > b.width {
			x, b.y = 0, b.y+1
		}
		b.parts = append(b.parts, formPart{r: Rect{x, b.y, width, 1}, draw: func(c *canvas, r Rect) *tea.Cursor {
			c.line(r.X, r.Y, r.Width, span{text, look.Current().Selected})
			return nil
		}})
		b.button(formChip{key: "tagx:" + tag, label: " × ", style: look.Current().Selected, act: func() {
			f.tags = slices.Delete(f.tags, i, i+1)
		}}, x+width, 3)
		x += width + 4
	}
	if x > 0 && b.width-x < 16 {
		x, b.y = 0, b.y+1
	}
	hint := ""
	if len(f.tags) == 0 {
		hint = "Type a tag, enter adds it"
	}
	b.input(partTag, &f.tag, x, b.width-x, fieldRows, hint)
	b.y += fieldRows
	most := 7
	if m.narrow() {
		most = 4
	}
	var chips []formChip
	for _, tag := range f.suggestions(most) {
		chips = append(chips, formChip{key: "add:" + tag, label: "+ " + clean(tag, false), style: look.Current().Quiet,
			act: func() {
				f.addTag(tag)
				f.tag, f.focus = field(""), partTag
			}})
	}
	if len(chips) > 0 {
		b.chips(chips)
	}
	b.y++
}

func (b *formBuild) systems() {
	f := b.f
	label := "Offered on"
	if len(f.os) == 0 {
		label += ", all of them while none is chosen"
	}
	b.label(label)
	var chips []formChip
	for _, o := range [][2]string{{snippets.OSLinux, "Linux"}, {snippets.OSMacOS, "macOS"}, {snippets.OSWindows, "Windows"}} {
		on := slices.Contains(f.os, o[0])
		chips = append(chips, pick("os:"+o[0], o[1], on, func() {
			if on {
				f.os = slices.DeleteFunc(slices.Clone(f.os), func(have string) bool { return have == o[0] })
			} else {
				f.os = append(slices.Clone(f.os), o[0])
			}
		}))
	}
	b.chips(chips)
}

// shells is which shell a command is written for.
func (b *formBuild) shells() {
	f := b.f
	if f.kind != snippets.KindCommand {
		return
	}
	b.y++
	b.label("Written for")
	var chips []formChip
	for _, s := range [][2]string{{snippets.ShellSh, "sh, bash, zsh"}, {snippets.ShellPowerShell, "PowerShell"}} {
		chips = append(chips, pick("sh:"+s[0], s[1], f.shell == s[0], func() { f.shell = s[0] }))
	}
	b.chips(chips)
}
