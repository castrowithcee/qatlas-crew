package files

import (
	"regexp"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// maxFormatted is the longest Markdown text that shows formatted.
const maxFormatted = 256 << 10

// Markdown files show formatted unless the user last chose their source.

// MarkdownChoice remembers which of the two views of Markdown the user chose last.
type MarkdownChoice interface {
	MarkdownSource() bool
	SetMarkdownSource(bool)
}

// ownChoice is a MarkdownChoice that lasts no longer than the area.
type ownChoice struct{ source bool }

func (c *ownChoice) MarkdownSource() bool     { return c.source }
func (c *ownChoice) SetMarkdownSource(s bool) { c.source = s }

const (
	doSource    = "files.source"
	doFormatted = "files.formatted"
)

var viewLabels = map[string]string{doSource: "Source", doFormatted: "Formatted"}

// markdownChoices opens a Markdown file of the list the other way than the last time.
func (a *Area) markdownChoices(t target) []ui.Choice {
	if !t.place.browsing() || t.name == "" || t.kind != api.FileKindFile || !isMarkdown(t.name) {
		return nil
	}
	what := doSource
	if a.Markdown.MarkdownSource() {
		what = doFormatted
	}
	return []ui.Choice{{Label: viewLabels[what], Msg: opMsg{t, what}}}
}

// openAs opens a file of the list in the way the entry of the menu names.
func (a *Area) openAs(t target, what string) {
	if what == opSource || what == opFormatted {
		a.Markdown.SetMarkdownSource(what == opSource)
	}
	a.openFile(t.root, t.path(t.name), ui.FileSpot{Edit: what == opEdit, Blame: what == opBlame})
}

// reader is what shows the text: the text view or the formatted one.
type reader interface {
	Act(tui.ActionID) bool
	Update(tea.KeyPressMsg) bool
	Paste(string) bool
	Wheel(int)
	Input() tui.InputFocus
	Click(tui.MouseResult) bool
	View(tui.Styles, int, int) (string, []tui.Target)
}

// reader is that of the shown document, nil while it has no text.
func (f *File) reader() reader {
	d := f.shownDoc()
	switch {
	case d.view == nil:
		return nil
	case d.md != nil && f.blame == nil:
		return d.md
	}
	return d.view
}

// formattable reports a Markdown text that can show formatted. A text over
// maxFormatted stays source, and so do blame and the versions it goes back to.
func (f *File) formattable() bool {
	d := f.doc
	return isMarkdown(f.path) && d.view != nil && d.message == "" && len(d.text) <= maxFormatted && f.blame == nil
}

// syncMarkdown makes or drops the formatted view as the file and the choice of
// the user say, and has it do the work that is due.
func (f *File) syncMarkdown() {
	if b := f.buf; b != nil && b.formattable {
		b.editor.SetFormatted(!f.Markdown.MarkdownSource())
	}
	d := f.doc
	switch {
	case f.blame != nil: // what was formatted stays for afterwards
		return
	case !f.formattable() || f.Markdown.MarkdownSource():
		if d.md != nil && d.view != nil && d.line == 0 {
			scrollTo(d.view, f.markdownLine(d.md)-1) // stay where the reader was
		}
		d.md = nil
		return
	case d.md == nil:
		d.md = f.newMarkdown()
		d.md.SetText(d.text)
		if top := f.topLine(d.view); d.line == 0 && top > 0 {
			d.line = top + 1
		}
	}
	if cmd := d.md.Parse(); cmd != nil {
		f.cmds = append(f.cmds, cmd)
	}
}

func (f *File) newMarkdown() *tui.MarkdownView {
	syntax := f.syntax
	v, err := tui.NewMarkdownView(tui.MarkdownViewSpec{
		Keys: tui.MarkdownViewKeys{
			Up: keyUp, Down: keyDown, PageUp: keyPageUp, PageDown: keyPageDown, First: keyFirst, Last: keyLast,
			Search: tui.ActionSearch, Enter: keyEnter, Back: tui.ActionBack, NextMatch: tui.ActionLogNextMatch,
			PrevMatch: tui.ActionLogPrevMatch, NextLink: tui.ActionMarkdownNextLink, PrevLink: tui.ActionMarkdownPrevLink,
		},
		Highlight: syntax.Highlight,
	}, f.keys, f.text)
	if err != nil {
		panic("the markdown view: " + err.Error())
	}
	return v
}

// position is what the status row says of the lines in sight. The view tells it no other way.
var position = regexp.MustCompile(`(\d+)-(\d+)(?:/| of )\d+`)

// markdownRows draws the view as it was last shown and returns the drawing and
// the first and last line of the text in sight.
func (f *File) markdownRows(v *tui.MarkdownView) (drawn string, from, to int) {
	out, _ := v.View(f.styles, f.textWidth, f.textHeight)
	drawn = ansi.Strip(out)
	all := position.FindAllStringSubmatch(drawn[strings.LastIndexByte(drawn, '\n')+1:], -1)
	if len(all) == 0 {
		return drawn, 1, 1
	}
	from, _ = strconv.Atoi(all[len(all)-1][1])
	to, _ = strconv.Atoi(all[len(all)-1][2])
	return drawn, from, to
}

// firstLine is the first line of d in sight.
func (f *File) firstLine(d *document) int {
	if d.md != nil {
		return f.markdownLine(d.md)
	}
	return f.topLine(d.view) + 1
}

// markdownLine is the first line of the text in sight.
func (f *File) markdownLine(v *tui.MarkdownView) int {
	_, from, _ := f.markdownRows(v)
	return from
}

// markdownGoTo brings the block with the line into sight, at the top if the text goes on far enough.
func (f *File) markdownGoTo(v *tui.MarkdownView, line int) {
	v.Act(keyFirst)
	drawn, from, to := f.markdownRows(v)
	for _, key := range []tui.ActionID{keyPageDown, keyDown} {
		for to < line && key == keyPageDown || from < line && key == keyDown {
			before := drawn
			v.Act(key)
			if drawn, from, to = f.markdownRows(v); drawn == before {
				return
			}
			if key == keyDown && from > line {
				v.Act(keyUp)
				return
			}
		}
	}
}

// jumpMarkdown is document.jump for the formatted view.
func (f *File) jumpMarkdown(d *document) bool {
	if d.line == 0 {
		return false
	}
	f.markdownGoTo(d.md, d.line)
	if d.query != "" {
		d.md.Act(tui.ActionSearch)
		d.md.Paste(d.query)
		d.md.Act(keyEnter)
	}
	d.line, d.query = 0, ""
	return true
}
