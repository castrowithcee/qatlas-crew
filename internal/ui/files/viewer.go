package files

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

const (
	// maxColored is the longest text that gets syntax colors.
	maxColored = 256 << 10
	maxLines   = 100_000
)

// document is what was read of the file.
type document struct {
	revision string
	view     *tui.TextView // nil until a text has come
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
}

type highlightedMsg struct {
	doc      *document
	revision string
	text     string
	spans    [][]tui.TextSpan
}

func (f *File) read() {
	d := f.doc
	req := api.FilesRead{FilesAt: f.at(), Revision: d.revision}
	if d.sudo {
		if !f.sudoOpen() {
			return // what was read with sudo stays
		}
		req.Sudo = true
	}
	ask(f, api.MethodFilesRead, req, func(res api.FileContent, err error) {
		if f.doc != d {
			return
		}
		f.took(d, res, err)
		if (err == nil || d.gone) && !res.Sudo && !d.content.ReadOnly && (!f.looked || err == nil && !res.Unchanged) {
			f.lookForDraft()
		}
	})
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
		d.message, d.revision, d.view = "Could not read the file: "+reason(err), "", nil
		if d.gone {
			d.message = "This file is gone. It was deleted, moved or renamed."
		}
		d.edit = false
		return
	}
	if res.Unchanged {
		return
	}
	d.revision, d.message = res.Revision, ""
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
		d.message, d.view = fmt.Sprintf("Too large to show: %d KiB.", res.Size>>10), nil
	case len(res.Text) > maxColored:
		f.setText(d, res.Text, nil)
	default:
		// Finding the colors can take seconds, which must not hold up a key.
		syntax, path, revision := f.syntax, f.path, res.Revision
		f.cmds = append(f.cmds, func() tea.Msg {
			return highlightedMsg{d, revision, res.Text, syntax.Highlight(path, res.Text)}
		})
	}
}

func (f *File) highlighted(msg highlightedMsg) {
	if msg.revision == msg.doc.revision {
		f.setText(msg.doc, msg.text, msg.spans)
	}
}

func (f *File) newView() *tui.TextView {
	v, err := tui.NewTextView(tui.TextViewSpec{
		Keys: tui.TextViewKeys{
			Up: keyUp, Down: keyDown, PageUp: keyPageUp, PageDown: keyPageDown, First: keyFirst, Last: keyLast,
			Search: tui.ActionSearch, Enter: keyEnter, Back: tui.ActionBack, NextMatch: tui.ActionLogNextMatch,
			PrevMatch: tui.ActionLogPrevMatch, Wrap: tui.ActionLogWrap, Numbers: tui.ActionTextNumbers,
		},
		MaxLines: maxLines, Numbers: true,
	}, f.keys, f.text)
	if err != nil {
		panic("the text view: " + err.Error())
	}
	return v
}

// setText shows the text where the one before it was read.
func (f *File) setText(d *document, text string, spans [][]tui.TextSpan) {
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
	if d.view == nil {
		d.view = f.newView()
		d.view.SetText(text, spans)
		if d.edit && f.doc == d {
			d.edit = false
			f.startEdit()
		}
		return
	}
	f.ClearSelection() // the text it was made in is gone
	top := f.topLine(d.view)
	d.view.SetText(text, spans)
	scrollTo(d.view, top)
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
	if d.query != "" {
		d.view.Act(tui.ActionSearch)
		d.view.Paste(d.query)
		d.view.Act(keyEnter)
	}
	d.line = 0
	return true
}
