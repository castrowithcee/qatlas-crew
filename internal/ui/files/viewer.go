package files

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

const (
	// maxColored is the longest text that gets syntax colors.
	maxColored = 256 << 10
	maxLines   = 100_000
)

// document is the open file. It keeps the folder it was opened from, so a
// space that moves does not take it away. Without one nothing is read.
type document struct {
	root, path string
	revision   string
	view       *tui.TextView // nil until a text has come
	yank       yank          // of its search
	message    string        // instead of the text
	note       string        // above the text
	edit       bool          // go on into the editor once the text is there
	// line and query are where to go once the view has been drawn.
	line  int
	query string

	owner   string // of a file of somebody else
	sudo    bool   // only sudo can read it
	asked   bool   // sudo was asked for
	content api.FileContent
}

type highlightedMsg struct {
	doc      *document
	revision string
	text     string
	spans    [][]tui.TextSpan
}

// openFile shows a file below root, at a line with the matches of query if
// line is not 0.
func (a *Area) openFile(p *place, root, path string, line int, query string) {
	p.file = &document{root: root, path: path, line: line, query: query}
	a.read(p)
}

func (a *Area) read(p *place) {
	d := p.file
	if d.root == "" {
		return // it only says why nothing was opened
	}
	req := api.FilesRead{FilesAt: api.FilesAt{Space: p.space, Root: d.root, Path: d.path}, Revision: d.revision}
	if d.sudo {
		if !a.sudoOpen() {
			return // what was read with sudo stays
		}
		req.Sudo = true
	}
	ask(a, api.MethodFilesRead, req, func(res api.FileContent, err error) {
		if p.file == d {
			a.took(d, res, err)
		}
	})
}

func (a *Area) took(d *document, res api.FileContent, err error) {
	if codeOf(err) == api.CodeNoRights && !d.asked && a.at != nil && a.at.file == d {
		d.asked = true
		d.message = "Could not read the file: " + reason(err)
		a.openWithSudo(a.at, d)
		return
	}
	if err != nil {
		var e *proto.Error
		d.message, d.revision, d.view, d.edit = "Could not read the file: "+reason(err), "", nil, false
		if errors.As(err, &e) && e.Code == api.CodeNotFound {
			d.message = "This file is gone."
		}
		return
	}
	if res.Unchanged {
		return
	}
	d.revision, d.message = res.Revision, ""
	d.owner, d.sudo, d.content = res.Owner, res.Sudo, res
	if res.Status == api.FileBinary || res.Status == api.FileTooLarge {
		d.edit = false // the reason shows instead
	}
	switch {
	case res.Status == api.FileBinary:
		d.message, d.view = "Binary file.", nil
	case res.Status == api.FileTooLarge:
		d.message, d.view = fmt.Sprintf("Too large to show: %d KiB.", res.Size>>10), nil
	case len(res.Text) > maxColored:
		a.setText(d, res.Text, nil)
	default:
		// Finding the colors can take seconds, which must not hold up a key.
		syntax, path, revision := a.syntax, d.path, res.Revision
		a.cmds = append(a.cmds, func() tea.Msg {
			return highlightedMsg{d, revision, res.Text, syntax.Highlight(path, res.Text)}
		})
	}
}

func (a *Area) highlighted(msg highlightedMsg) {
	if msg.revision == msg.doc.revision {
		a.setText(msg.doc, msg.text, msg.spans)
	}
}

func (a *Area) newView() *tui.TextView {
	v, err := tui.NewTextView(tui.TextViewSpec{
		Keys: tui.TextViewKeys{
			Up: keyUp, Down: keyDown, PageUp: keyPageUp, PageDown: keyPageDown, First: keyFirst, Last: keyLast,
			Search: tui.ActionSearch, Enter: keyEnter, Back: tui.ActionBack, NextMatch: tui.ActionLogNextMatch,
			PrevMatch: tui.ActionLogPrevMatch, Wrap: tui.ActionLogWrap, Numbers: tui.ActionTextNumbers,
		},
		MaxLines: maxLines, Numbers: true,
	}, a.keys, a.text)
	if err != nil {
		panic("the text view: " + err.Error())
	}
	return v
}

// setText shows the text where the one before it was read.
func (a *Area) setText(d *document, text string, spans [][]tui.TextSpan) {
	if d.view == nil {
		d.view = a.newView()
		d.view.SetText(text, spans)
		if d.edit && a.at != nil && a.at.file == d {
			d.edit = false
			a.startEdit(a.at)
		}
		return
	}
	a.ClearSelection() // the text it was made in is gone
	top := a.topLine(d.view)
	d.view.SetText(text, spans)
	scrollTo(d.view, top)
}

// topLine is the index of the first line on the screen, which the view only
// tells by the number it draws there.
func (a *Area) topLine(v *tui.TextView) int {
	if !v.LineNumbers() {
		v.Act(tui.ActionTextNumbers)
		defer v.Act(tui.ActionTextNumbers)
	}
	out, _ := v.View(a.styles, max(a.width, 40), max(a.height, 2))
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
