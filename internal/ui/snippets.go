package ui

import (
	"strings"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	snippetNameWidth = 22
	snippetTagWidth  = 10
)

// showSnippets opens the collection, to put a snippet into the pane.
func (m *Model) showSnippets(pane state.ID) { m.listSnippets(m.readSnippets(pane), "") }

// listSnippets opens the window with the snippet of key chosen, "" for the
// first.
func (m *Model) listSnippets(book snippetBook, key string) {
	list := &searchList{title: "Snippets", note: "also in Qatlas Files", hint: "Search name, text or tag", pickOnly: true,
		rows: func(m *Model, words []string, _, width int) []listRow { return m.snippetRows(book, words, width) }}
	list.chosen = key
	button := func(b listButton, run func(*Model, snippetEntry)) {
		b.run = func(m *Model, s *searchList, id string) {
			if s.chosenRow(s.layout(m).rows) < 0 {
				return // the search hides it
			}
			if e, ok := book.find(id); ok {
				run(m, e)
			}
		}
		list.buttons = append(list.buttons, b)
	}
	some := len(book.offered()) > 0
	if some {
		button(listButton{key: "enter", label: "Insert", main: true}, func(m *Model, e snippetEntry) { m.useSnippet(book, e.Snippet, false) })
		if m.side.snippetRun() {
			button(listButton{key: "ctrl+enter", label: "Run"}, func(m *Model, e snippetEntry) { m.useSnippet(book, e.Snippet, true) })
		}
	}
	if book.writable() {
		// New needs no chosen snippet.
		list.buttons = append(list.buttons, listButton{label: "New", manage: true, run: func(m *Model, _ *searchList, _ string) {
			m.editSnippet(book, nil)
		}})
		if some {
			button(listButton{label: "Edit", manage: true}, func(m *Model, e snippetEntry) { m.editSnippet(book, &e) })
			button(listButton{label: "Delete", manage: true}, func(m *Model, e snippetEntry) { m.askDeleteSnippet(book, e) })
		}
	}
	m.show(list)
}

// snippetRows lists what could not be read, then the snippets of the shell
// that hold all words, or why there are none.
func (m *Model) snippetRows(b snippetBook, words []string, width int) []listRow {
	quiet := look.Current().Quiet
	var out []listRow
	say := func(text string, style uv.Style) {
		for _, line := range wrapped(m, clean(text, false), width-2) {
			out = append(out, listRow{spans: []span{{" " + line, style}}})
		}
	}
	for _, why := range b.problems {
		say("⚠ "+why, changedStyle())
	}
	offered := b.offered()
	switch {
	case m.side.SnippetsDir == "":
		say("There is no snippet folder here.", quiet)
	case b.err != nil:
		say(b.err.Error(), quiet)
	case len(b.all) == 0:
		say("No snippets yet.", quiet)
	case len(offered) == 0:
		say("No snippets for this shell.", quiet)
	}
	for _, e := range offered {
		if holdsAll(clean(e.Name+" "+e.Command+" "+strings.Join(e.Tags, " "), false), words) {
			out = append(out, m.snippetRow(e, width)...)
		}
	}
	return out
}

// snippetRow is one line of name, command and tags, in the narrow view a line
// of the name and one of the command.
func (m *Model) snippetRow(e snippetEntry, width int) []listRow {
	sn := e.Snippet
	cut := func(s string, w int) string { return m.method.Truncate(clean(s, false), max(w, 0), "…") }
	id, bold, quiet := e.key(), uv.Style{Attrs: uv.AttrBold}, look.Current().Quiet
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
