package ui

import (
	"slices"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-kit/snippets"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	snippetID        = "n:" // before the name, as the id of a row
	snippetNameWidth = 22
	snippetTagWidth  = 10
)

// snippetBook is the collection as the window read it, for the pane it was
// opened for.
type snippetBook struct {
	pane  state.ID
	shell string // which the snippets must be written for
	file  *snippets.File
	seen  snippets.Revision
	all   []snippets.Snippet
	err   error
}

// snippetShell is the shell of the snippets for a program. For an unknown one
// it is sh, as in the kit.
func snippetShell(program string) string {
	switch programKey(program) {
	case "pwsh", "powershell":
		return snippets.ShellPowerShell
	}
	return snippets.ShellSh
}

func programKey(program string) string {
	return strings.TrimSuffix(strings.ToLower(program), ".exe")
}

func (m *Model) readSnippets(pane state.ID) snippetBook {
	b := snippetBook{pane: pane, shell: snippetShell(m.client.Pane(pane).Program)}
	if m.side.SnippetsFile == "" {
		return b
	}
	if b.file, b.err = snippets.New(m.side.SnippetsFile); b.err == nil {
		b.all, b.seen, b.err = b.file.Load()
	}
	return b
}

// writable reports whether the collection may be changed: never a damaged or a
// newer one.
func (b snippetBook) writable() bool { return b.file != nil && b.err == nil }

func (b snippetBook) offered() []snippets.Snippet {
	return slices.DeleteFunc(slices.Clone(b.all), func(s snippets.Snippet) bool { return s.ShellOf() != b.shell })
}

// showSnippets opens the collection, to put a snippet into the pane.
func (m *Model) showSnippets(pane state.ID) { m.listSnippets(m.readSnippets(pane), "") }

// listSnippets opens the window with the snippet called name chosen, "" for
// the first.
func (m *Model) listSnippets(book snippetBook, name string) {
	list := &searchList{title: "Snippets", note: "also in Qatlas Files", hint: "Search name, text or tag", pickOnly: true,
		rows: func(m *Model, words []string, _, width int) []listRow { return m.snippetRows(book, words, width) }}
	if name != "" {
		list.chosen = snippetID + name
	}
	button := func(b listButton, run func(*Model, snippets.Snippet)) {
		b.run = func(m *Model, s *searchList, id string) {
			if s.chosenRow(s.layout(m).rows) < 0 {
				return // the search hides it
			}
			if i := slices.IndexFunc(book.all, func(sn snippets.Snippet) bool { return snippetID+sn.Name == id }); i >= 0 {
				run(m, book.all[i])
			}
		}
		list.buttons = append(list.buttons, b)
	}
	some := len(book.offered()) > 0
	if some {
		button(listButton{key: "enter", label: "Insert", main: true}, func(m *Model, sn snippets.Snippet) { m.useSnippet(book, sn, false) })
		if m.side.snippetRun() {
			button(listButton{key: "ctrl+enter", label: "Run"}, func(m *Model, sn snippets.Snippet) { m.useSnippet(book, sn, true) })
		}
	}
	if book.writable() {
		// New needs no chosen snippet.
		list.buttons = append(list.buttons, listButton{label: "New", manage: true, run: func(m *Model, _ *searchList, _ string) {
			m.editSnippet(book, nil)
		}})
		if some {
			button(listButton{label: "Edit", manage: true}, func(m *Model, sn snippets.Snippet) { m.editSnippet(book, &sn) })
			button(listButton{label: "Delete", manage: true}, func(m *Model, sn snippets.Snippet) { m.askDeleteSnippet(book, sn.Name) })
		}
	}
	m.show(list)
}

// snippetRows lists the snippets of the shell that hold all words, or why
// there are none.
func (m *Model) snippetRows(b snippetBook, words []string, width int) []listRow {
	quiet := look.Current().Quiet
	say := func(text string) (out []listRow) {
		for _, line := range wrapped(m, clean(text, false), width-2) {
			out = append(out, listRow{spans: []span{{" " + line, quiet}}})
		}
		return out
	}
	offered := b.offered()
	switch {
	case m.side.SnippetsFile == "":
		return say("There is no snippet file here.")
	case b.err != nil:
		return say(b.err.Error())
	case len(b.all) == 0:
		return say("No snippets yet.")
	case len(offered) == 0:
		return say("No snippets for this shell.")
	}
	var out []listRow
	for _, sn := range offered {
		if holdsAll(clean(sn.Name+" "+sn.Command+" "+strings.Join(sn.Tags, " "), false), words) {
			out = append(out, m.snippetRow(sn, width)...)
		}
	}
	return out
}

// snippetRow is one line of name, command and tags, in the narrow view a line
// of the name and one of the command.
func (m *Model) snippetRow(sn snippets.Snippet, width int) []listRow {
	cut := func(s string, w int) string { return m.method.Truncate(clean(s, false), max(w, 0), "…") }
	id, bold, quiet := snippetID+sn.Name, uv.Style{Attrs: uv.AttrBold}, look.Current().Quiet
	tags, style := strings.Join(sn.Tags, ", "), look.Current().Accent
	if snippetProblem(sn) != "" {
		tags, style = "⚠ no run", changedStyle()
	}
	if m.narrow() {
		head := []span{{" " + cut(sn.Name, width-2), bold}}
		if snippetProblem(sn) != "" {
			head = append(head, span{"  " + tags, style})
		}
		return []listRow{{id: id, spans: head}, {id: id, tail: true, spans: []span{{"   " + cut(sn.Command, width-3), quiet}}}}
	}
	name := m.pad(cut(sn.Name, snippetNameWidth), snippetNameWidth)
	command := width - snippetNameWidth - snippetTagWidth - 5
	return []listRow{{id: id, spans: []span{
		{" " + name, bold}, {"  " + m.pad(cut(sn.Command, command), command), quiet}, {"  " + cut(tags, snippetTagWidth), style},
	}}}
}
