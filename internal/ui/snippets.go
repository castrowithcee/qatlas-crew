package ui

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetlist"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// snippetWindow is the list of the snippets: what the kit has for the search and
// the filters, in sections for the sources.
type snippetWindow struct {
	*searchList
	book    snippetBook
	sources []string // by the number of the filter, "" for all of them
	tag     string   // that all must have, "" for any
	anyOS   bool     // also those for another system
	away    bool     // there are some for another system
	seen    string   // the state of the folder that the book shows
}

// showSnippets opens the collection, to put a snippet into the pane.
func (m *Model) showSnippets(pane state.ID) { m.listSnippets(m.readSnippets(pane), "") }

// listSnippets opens the window with the snippet of key chosen, "" for the
// first.
func (m *Model) listSnippets(book snippetBook, key string) {
	w := &snippetWindow{book: book, sources: []string{""}, away: book.away() > 0, searchList: &searchList{title: "Snippets",
		note: "also in Qatlas Files", hint: "Search name, text or tag", pickOnly: true}}
	w.rows, w.more = w.list, w.narrowing
	w.link = func(m *Model, tag string) { w.narrow(m, func() { w.tag = tag }) }
	w.offer = func(m *Model, link string) { m.takeOffer(w, link) }
	m.snippetList = w
	w.chooseSource(m)
	w.reveal(key)
	w.addButtons(m)
	m.show(w.searchList)
}

// chooseSource offers the sources, if there are several, and takes the one that
// was chosen last.
func (w *snippetWindow) chooseSource(m *Model) {
	b := w.book
	if b.held == nil || len(b.held.Sources) < 2 {
		return
	}
	w.filters = []string{"All"}
	for _, own := range []bool{true, false} {
		for _, s := range b.held.Sources {
			if s.Own == own {
				w.sources = append(w.sources, s.Name)
				w.filters = append(w.filters, clean(b.label(s.Name), false))
			}
		}
	}
	w.only = max(slices.Index(w.sources, m.side.SnippetSource), 0)
	w.filtered = func(m *Model, only int) {
		m.side.SnippetSource = w.sources[only]
		m.side.save()
	}
}

// reveal chooses the snippet of key and drops the filters that would hide it.
func (w *snippetWindow) reveal(key string) {
	w.chosen = key
	e, ok := w.book.find(key)
	shows := func() bool {
		v := w.book.view(w.query(w.only, ""))
		return slices.ContainsFunc(slices.Concat(v.Own, v.Others), func(l snippetlist.Entry) bool { return newSnippetEntry(l).key() == key })
	}
	if !ok || shows() {
		return
	}
	if w.only = 0; !e.listed.Own {
		// One of others that was never used shows only below its own filter.
		w.only = max(slices.Index(w.sources, e.source), 0)
	}
	w.anyOS = !shows()
}

func (w *snippetWindow) addButtons(m *Model) {
	b := w.book
	button := func(l listButton, run func(*Model, snippetEntry)) {
		l.run = func(m *Model, s *searchList, id string) {
			if s.chosenRow(s.layout(m).rows) < 0 {
				return // the search hides it
			}
			if e, ok := b.find(id); ok {
				run(m, e)
			}
		}
		w.buttons = append(w.buttons, l)
	}
	some := len(b.all) > 0
	if some {
		button(listButton{key: "enter", label: "Insert", main: true}, func(m *Model, e snippetEntry) { m.useSnippet(b, e, false) })
		if m.side.snippetRun() {
			button(listButton{key: "ctrl+enter", label: "Run"}, func(m *Model, e snippetEntry) { m.useSnippet(b, e, true) })
		}
	}
	if b.writable() {
		// New needs no chosen snippet.
		w.buttons = append(w.buttons, listButton{label: "New", manage: true, run: func(m *Model, _ *searchList, _ string) {
			m.editSnippet(b, nil)
		}})
	}
	if some {
		button(listButton{label: "Edit", manage: true, with: b.canEdit}, func(m *Model, e snippetEntry) { m.editSnippet(b, &e) })
		button(listButton{label: "Delete", manage: true, with: b.canDelete}, func(m *Model, e snippetEntry) { m.askDeleteSnippet(b, e) })
	}
}

// canEdit reports whether the snippet of key can be changed, or an own version
// of it made.
func (b snippetBook) canEdit(key string) bool {
	e, ok := b.find(key)
	return ok && (b.writable() || b.canWrite(e.source))
}

func (b snippetBook) canDelete(key string) bool {
	e, ok := b.find(key)
	return ok && b.canWrite(e.source)
}

// deleteNote is what else a person should know before e is deleted, "" for nothing.
func (b snippetBook) deleteNote(e snippetEntry) string {
	if !b.own(e.source) {
		return "It is gone for everyone who uses " + clean(b.label(e.source), false) + "."
	}
	from, id, _ := strings.Cut(e.Replaces, "/")
	i := slices.IndexFunc(b.others(), func(name string) bool { return strings.EqualFold(name, from) })
	if i < 0 {
		return ""
	}
	s, _ := b.source(b.others()[i])
	there := slices.ContainsFunc(s.Contents.Snippets, func(o snippets.Stored) bool { return strings.EqualFold(o.ID, id) })
	if e.script() {
		there = slices.ContainsFunc(s.Contents.Scripts, func(o snippets.StoredScript) bool { return strings.EqualFold(o.Path, id) })
	}
	if there {
		return "The original from " + clean(b.label(s.Name), false) + " comes back."
	}
	return ""
}

func (w *snippetWindow) query(only int, search string) snippetlist.Query {
	q := snippetlist.Query{Search: search, Source: w.sources[only], Tag: w.tag, System: w.book.system}
	if w.anyOS {
		q.System = ""
	}
	return q
}

// narrow changes what the list shows.
func (w *snippetWindow) narrow(m *Model, change func()) {
	change()
	w.restart()
	m.relayout()
}

// narrowing are the tag that was chosen, and the system if that leaves
// something out.
func (w *snippetWindow) narrowing() (out []listChip) {
	if w.tag != "" {
		out = append(out, listChip{label: clean(w.tag, false) + " ×", tip: "No longer only this tag", on: true, clears: true,
			press: func(m *Model) { w.narrow(m, func() { w.tag = "" }) }})
	}
	if w.away {
		label := systemNames[w.book.system] + " ×"
		if w.anyOS {
			label = "○ " + systemNames[w.book.system] + " only"
		}
		out = append(out, listChip{label: label, tip: "Show what runs on this system, or everything", on: !w.anyOS, end: true,
			press: func(m *Model) { w.narrow(m, func() { w.anyOS = !w.anyOS }) }})
	}
	return out
}

// list are the rows: what could not be read, the own snippets, a section for
// each other source, and what only a search finds.
func (w *snippetWindow) list(m *Model, words []string, only, width int) []listRow {
	b, v := w.book, w.book.view(w.query(only, strings.Join(words, " ")))
	var out []listRow
	for _, why := range b.problems {
		out = append(out, noteRows(m, "⚠ "+why, changedStyle(), width)...)
	}
	if len(v.Own)+len(v.Others) == 0 {
		if why := w.empty(m, len(words) > 0 || w.tag != "" || only > 0, v); why != "" {
			out = append(out, noteRows(m, why, look.Current().Quiet, width)...)
		}
	}
	for _, e := range v.Own {
		out = append(out, m.snippetRow(b, newSnippetEntry(e), width)...)
	}
	for _, name := range b.others() {
		for i, e := range ofSource(v.Others, name) {
			if i == 0 {
				out = append(out, listRow{spans: []span{{" " + clean(b.label(name), false), look.Current().Head}}})
			}
			out = append(out, m.snippetRow(b, newSnippetEntry(e), width)...)
		}
	}
	out = append(out, m.moreRows(b, v.Rest, width)...)
	if len(words) == 0 && b.offer && !m.side.SnippetOfferClosed {
		out = append(out, m.offerRows(width)...)
	}
	return out
}

// ofSource are the entries of a source, in their order.
func ofSource(entries []snippetlist.Entry, name string) []snippetlist.Entry {
	return slices.DeleteFunc(slices.Clone(entries), func(e snippetlist.Entry) bool { return e.Source != name })
}

// empty is why nothing is listed, "" if that is said already.
func (w *snippetWindow) empty(m *Model, narrowed bool, v snippetlist.View) string {
	b := w.book
	switch {
	case m.side.SnippetsDir == "":
		return "There is no snippet folder here."
	case b.err != nil:
		return b.err.Error()
	case narrowed:
		return "Nothing matches."
	case len(b.all) == 0 && len(b.problems) > 0:
		return ""
	case v.Hidden > 0 && v.Rest == 0:
		return "No snippets for this terminal."
	}
	return "No snippets yet."
}

func noteRows(m *Model, text string, style uv.Style, width int) (out []listRow) {
	for _, line := range wrapped(m, clean(text, false), width-2) {
		out = append(out, listRow{spans: []span{{" " + line, style}}})
	}
	return out
}

// moreRows say how many snippets of others only a search finds.
func (m *Model) moreRows(b snippetBook, rest, width int) []listRow {
	if rest == 0 {
		return nil
	}
	return append([]listRow{{}}, noteRows(m, b.more(rest), look.Current().Quiet, width)...)
}
