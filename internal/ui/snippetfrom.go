package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/snippets"

	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// What the form says about a text that was not selected here.
const (
	fromProgram   = "This is the text that the program in this pane copied last."
	fromClipboard = "This text is from the clipboard of this machine."
	noClipboard   = "No text could be read from the clipboard of this machine."
)

// programCopy is the last text a program copied, as long as nothing else was
// copied since. A pane counts only with the connection to its machine.
type programCopy struct {
	of   *client.Client
	pane state.ID
	text string
}

func (p programCopy) in(c *client.Client, pane state.ID) string {
	if p.of != c || p.pane != pane {
		return ""
	}
	return p.text
}

// outdatedBy forgets the copy if text shows that something else was copied.
func (p *programCopy) outdatedBy(text string) {
	if text != "" && unixLines(text) != unixLines(p.text) { // terminals change line breaks
		*p = programCopy{}
	}
}

// takeProgramCopy puts what a program copied on the clipboard.
func (m *Model) takeProgramCopy() {
	if text, pane, ok := m.client.Copied(); ok {
		m.clip = text
		m.texts.program = programCopy{of: m.client.Client, pane: pane, text: text}
	}
}

func unixLines(text string) string {
	return strings.TrimRight(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), "\n")
}

// saveSelection opens the form for a new snippet with the text selected in the
// pane. Without one it takes what the program in the pane copied last, else the
// clipboard if that program takes the mouse and so selects by itself.
func (m *Model) saveSelection(pane state.ID) {
	// A nil text is still on its way.
	marked := m.mark.pane == pane && (m.mark.text == nil || *m.mark.text != "")
	b := m.readSnippets(pane)
	if !b.writable() {
		m.clearSelection()
		m.listSnippets(b, "") // says why
		return
	}
	f := &snippetForm{book: b, focus: partName, in: ownSource, kind: snippets.KindCommand, shell: b.shell, alone: true}
	if m.client.Pane(pane).Agent != "" {
		f.kind = snippets.KindText
	}
	if marked && m.mark.text != nil {
		f.base.Command = *m.mark.text
	}
	m.openSnippetForm(f)
	switch {
	case marked && m.mark.text == nil:
		// The form is open already, so that no key goes to the program.
		m.selectedText(pane, func(text string) { f.fill(m, text) })
	case !marked:
		m.fillFromCopies(f, pane)
	}
	m.clearSelection()
}

// fillFromCopies reads the clipboard for the form, which is open meanwhile. It also
// tells whether something else was copied since the program did, in any application.
func (m *Model) fillFromCopies(f *snippetForm, pane state.ID) {
	screen := m.client.Screen(pane)
	mouse := screen != nil && screen.Mouse != proto.MouseOff
	copied := unixLines(m.texts.program.in(m.client.Client, pane))
	if copied == "" && !mouse {
		return
	}
	read := m.texts.reader()
	m.later = append(m.later, func() tea.Msg { return snippetClip{f, copied, read(), mouse} })
}

type snippetClip struct {
	form         *snippetForm
	copied, text string // by the program, and on the clipboard
	mouse        bool   // the program takes it
}

func (c snippetClip) fire(m *Model) {
	switch text := unixLines(c.text); {
	case c.form.body() != "":
	case c.copied != "" && (text == "" || text == c.copied):
		if c.form.fill(m, c.copied) {
			c.form.tookOver(m, fromProgram)
		}
	case !c.mouse:
	case text == "":
		c.form.sayAt(partText, look.LevelWarning, noClipboard)
		m.relayout()
	case c.form.fill(m, text):
		c.form.tookOver(m, fromClipboard)
	}
}

// tookOver says where the text is from. Text from elsewhere may be a password,
// so it is checked now and not only on saving.
func (f *snippetForm) tookOver(m *Model, from string) {
	f.warned = secretText.MatchString(f.body())
	f.sayAt(partText, look.LevelHint, from)
	m.relayout()
}

// fill puts in the text that was not known when the form opened, and reports
// whether it did.
func (f *snippetForm) fill(m *Model, text string) bool {
	if f.text == nil || f.body() != "" {
		return false
	}
	if err := f.text.Load(strings.TrimRight(text, "\n")); err != nil {
		f.sayAt(partText, look.LevelWarning, "The text cannot be used: "+err.Error())
		m.relayout()
		return false
	}
	f.syncVars()
	f.start.text = f.body()
	m.relayout()
	return true
}
