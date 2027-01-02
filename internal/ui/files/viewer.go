package files

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/texts"
)

// document is what was read of the file.
type document struct {
	revision string
	view     *tui.TextView      // nil until a text has come
	stop     context.CancelFunc // ends the coloring of view
	text     string
	md       *tui.MarkdownView // the formatted view of a Markdown file, while it shows
	message  string            // instead of the text
	note     string            // above the text
	edit     bool              // go on into the editor once the text is there
	// line and query are where to go once the view has been drawn.
	line  int
	query string

	owner   string // of a file of somebody else
	sudo    bool   // only sudo can read it
	denied  bool   // it could be read with sudo
	gone    bool
	content api.FileContent

	// Of a text that came in parts.
	large    bool
	stamp    string
	stopped  bool               // the user ended the loading, so it does not start by itself
	old      string             // why the text is not the newest
	next     *tui.TextView      // has the text already
	stopNext context.CancelFunc // ends the coloring of next
	outdated bool               // a newer server could show it
}

// unseen reports that nothing of the file shows yet, so that the user waits for it.
func (d *document) unseen() bool { return d.view == nil && d.message == "" }

// drop ends what is still done for a document that does not show again.
func (d *document) drop() {
	if d.stop != nil {
		d.stop()
	}
	if d.next != nil {
		d.stopNext()
	}
}

func (f *File) read() { f.readAgain(nil) }

// readAgain is read for a caller that has the content the file should hold by now.
func (f *File) readAgain(have *api.FileContent) {
	d := f.doc
	if d.stopped || slices.ContainsFunc(f.moves, func(m *move) bool { return m.of == d }) {
		return
	}
	r := reading{of: d, what: "Loading", revision: d.revision, stamp: d.stamp, large: d.large, waited: d.unseen(), show: d}
	if have != nil {
		r.revision, r.stamp, r.have, r.large = have.Revision, "", have, true
	}
	if d.sudo {
		if !f.sudoOpen() {
			return // what was read with sudo stays
		}
		r.sudo = true
	}
	f.fetchFile(ask[api.FileContent], r, func(res texts.File, err error) {
		if f.doc != d {
			d.drop()
			return
		}
		if f.keepsOld(d, err) {
			return
		}
		f.tookFile(d, res, err)
		if (err == nil || d.gone) && !res.Sudo && !d.content.ReadOnly && (!f.looked || err == nil && !res.Unchanged) {
			f.lookForDraft()
		}
	})
}

// tookFile is took for a text that may have come in parts.
func (f *File) tookFile(d *document, res texts.File, err error) {
	f.took(d, res.FileContent, err)
	if err == nil {
		d.stamp = res.Stamp
	}
}

func (f *File) took(d *document, res api.FileContent, err error) {
	if d.sudo && codeOf(err) == api.CodeSudoClosed {
		f.client.Sudo.Open = false
		return // what was read with sudo stays
	}
	// Without the user nothing asks: the tab may be one of the last time, beside what they type into.
	if d.denied = codeOf(err) == api.CodeNoRights; d.denied && (f.mayAsk || f.sudoOpen()) {
		f.mayAsk, d.message = false, "Could not read the file: "+reason(err)
		f.openWithSudo(d)
		return
	}
	f.mayAsk = false
	if d.gone = isGone(err); err != nil {
		d.message, d.revision, d.view, d.large = "Could not read the file: "+reason(err), "", nil, false
		if d.gone {
			d.message = "This file is gone. It was deleted, moved or renamed."
		}
		d.edit = false
		return
	}
	if res.Unchanged {
		return
	}
	d.revision, d.message, d.outdated = res.Revision, "", false
	d.large = res.Status == api.FileText && large(res.Size)
	d.owner, d.sudo, d.content = res.Owner, res.Sudo, res
	if res.ReadOnly {
		d.edit = false
	}
	if res.Status == api.FileBinary || res.Status == api.FileTooLarge {
		d.edit = false // the reason shows instead
	}
	switch {
	case res.Status == api.FileBinary:
		d.message, d.view = "Binary file.", nil
	case res.Status == api.FileTooLarge:
		d.view = nil
		d.message, d.outdated = f.tooLarge(res)
	default:
		f.setText(d, res.Text)
	}
}

func (f *File) newView(life context.Context) *tui.TextView {
	v, err := tui.NewTextView(tui.TextViewSpec{
		Keys: tui.TextViewKeys{
			Up: keyUp, Down: keyDown, PageUp: keyPageUp, PageDown: keyPageDown, First: keyFirst, Last: keyLast,
			Search: tui.ActionSearch, Enter: keyEnter, Back: tui.ActionBack, NextMatch: tui.ActionLogNextMatch,
			PrevMatch: tui.ActionLogPrevMatch, Wrap: tui.ActionLogWrap, Numbers: tui.ActionTextNumbers,
		},
		MaxLines: tui.TextViewMaxLines, Numbers: true, HighlightParts: f.colorer(life),
	}, f.keys, f.text)
	if err != nil {
		panic("the text view: " + err.Error())
	}
	return v
}

// setText shows the text where the one before it was read. The colors follow.
func (f *File) setText(d *document, text string) {
	d.text = text
	if d.md != nil { // formatted it stays at the line it was
		if d.line == 0 && f.blame == nil {
			d.line = f.markdownLine(d.md)
		}
		d.md.SetText(text)
	}
	defer func() {
		if f.blame != nil && d == f.shownDoc() {
			f.askBlame(f.version())
		}
	}()
	fresh := d.view == nil
	switch {
	case d.next != nil:
		f.showNext(d)
	case fresh:
		d.drop() // the view before a message took its place
		life, stop := context.WithCancel(f.life)
		d.view, d.stop = f.newView(life), stop
		d.view.SetText(text, nil)
	default:
		f.ClearSelection() // the text it was made in is gone
		top := f.topLine(d.view)
		d.view.SetText(text, nil)
		scrollTo(d.view, top)
	}
	if fresh && d.edit && f.doc == d {
		d.edit = false
		f.startEdit()
	}
}

// showNext puts the view that has the new text already in the place of the one that shows.
func (f *File) showNext(d *document) {
	next, stop := d.next, d.stopNext
	d.next, d.stopNext = nil, nil
	if was := d.view; was != nil {
		f.ClearSelection()
		if d.line == 0 {
			d.line, d.query = f.topLine(was)+1, ""
		}
		if was.Wrapping() != next.Wrapping() {
			next.Act(tui.ActionLogWrap)
		}
		if was.LineNumbers() != next.LineNumbers() {
			next.Act(tui.ActionTextNumbers)
		}
	}
	d.drop()
	d.view, d.stop = next, stop
}

// topLine is the index of the first line on the screen, which the view only
// tells by the number it draws there.
func (f *File) topLine(v *tui.TextView) int {
	if !v.LineNumbers() {
		v.Act(tui.ActionTextNumbers)
		defer v.Act(tui.ActionTextNumbers)
	}
	out, _ := v.View(f.styles, max(f.width, 40), max(f.height, 2))
	first, _, _ := strings.Cut(ansi.Strip(out), "\n")
	for _, field := range strings.Fields(first) {
		if n, err := strconv.Atoi(field); err == nil {
			return n - 1
		}
	}
	return 0
}

func scrollTo(v *tui.TextView, line int) {
	v.Act(keyFirst)
	v.Wheel(line / tui.WheelTextLines)
	for range line % tui.WheelTextLines {
		v.Act(keyDown)
	}
}

// jump goes to the line a search found, once the view knows its size.
func (d *document) jump() bool {
	if d.line == 0 || d.view == nil {
		return false
	}
	scrollTo(d.view, d.line-1)
	if d.query != "" && !d.large {
		d.view.Act(tui.ActionSearch)
		d.view.Paste(d.query)
		d.view.Act(keyEnter)
	}
	d.line = 0
	return true
}
