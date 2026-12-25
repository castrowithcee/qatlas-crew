package ui

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-kit/snippets"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// actionsKey opens the list of actions everywhere, areaActionsKey in an
	// area that takes no text.
	actionsKey     = "ctrl+space"
	areaActionsKey = ":"

	commandNameWidth = 30
)

// actionsKeyOpens reports that the key is one for the list of actions now. A
// binding of the user for it goes first.
func (m *Model) actionsKeyOpens(name string) bool {
	if m.picker != nil || m.rename != nil || m.prefix {
		return false
	}
	switch name {
	case actionsKey:
		_, bound := m.keymap().Direct(name)
		return !bound && !m.keymap().IsPrefix(name)
	case areaActionsKey:
		if m.prompt != nil || m.mode.kind != noMode || !m.areaHasKeys() {
			return false
		}
		lister, ok := m.shownArea().(ActionLister)
		return ok && !lister.Typing()
	}
	return false
}

// actionsKey opens the list of actions. Pressed again in the empty list it goes
// on to the program.
func (m *Model) actionsKey(k hostKey, name string) bool {
	if list, ok := m.pop.(*searchList); ok && list.title == actionsTitle {
		if name != actionsKey || list.input.String() != "" {
			return false
		}
		if k.IsRepeat {
			return true // still the key that opened it
		}
		m.closePopup()
		delete(m.swallowed, k.Code)
		if m.prompt == nil {
			m.typed(k)
		}
		return true
	}
	if m.pop != nil || !m.actionsKeyOpens(name) {
		return false
	}
	m.swallowed[k.Code] = true
	m.showActions()
	return true
}

const actionsTitle = "Actions"

// showActions opens the list of everything that can be done.
func (m *Model) showActions() {
	m.endPrefix()
	m.leaveMode()
	scope := m.commandScope()
	book := snippetBook{}
	if scope.pane != "" {
		book = m.readSnippets(scope.pane)
	}
	all := func(m *Model, words []string) []command {
		out := m.commands(scope)
		if len(words) == 0 {
			return slices.DeleteFunc(out, func(c command) bool { return c.find })
		}
		return ranked(append(out, snippetCommands(scope, book)...), words)
	}
	list := &searchList{title: actionsTitle, hint: "What do you want to do?",
		rows: func(m *Model, words []string, _, width int) []listRow {
			return m.commandRows(all(m, words), len(words) == 0, width)
		}}
	list.buttons = []listButton{{key: "enter", main: true, run: func(m *Model, s *searchList, id string) {
		if s.chosenRow(s.layout(m).rows) < 0 {
			return
		}
		list := all(m, strings.Fields(strings.ToLower(s.input.String())))
		if i := slices.IndexFunc(list, func(c command) bool { return c.id == id }); i >= 0 {
			m.closePopup()
			if m.client == scope.on {
				list[i].run(m)
			}
		}
	}}}
	m.show(list)
}

func snippetCommands(s commandScope, b snippetBook) (out []command) {
	for _, sn := range b.offered() {
		out = append(out, command{id: snippetID + sn.Name, name: clean(sn.Name, false), find: true,
			desc: "Snippet · " + clean(sn.Command, false), run: func(m *Model) { m.pickSnippet(s, b, sn) }})
	}
	return out
}

// pickSnippet puts a snippet into the prompt that is being written, else into
// the terminal.
func (m *Model) pickSnippet(s commandScope, b snippetBook, sn snippets.Snippet) {
	if m.prompt != nil {
		m.promptPaste(snippetValue(sn.Command))
		return
	}
	if s.pane != "" {
		m.useSnippet(b, sn, false)
	}
}

// rank is how well a command matches the words, the lower the better, and
// whether it does. First letters go first: "sr" is "Split right".
func rank(c command, words []string) (int, bool) {
	name, typed := strings.ToLower(c.name), strings.Join(words, " ")
	var first strings.Builder
	for _, w := range strings.FieldsFunc(name, func(r rune) bool { return unicode.IsSpace(r) || r == '-' }) {
		first.WriteRune([]rune(w)[0])
	}
	switch {
	case strings.HasPrefix(first.String(), typed):
		return 0, true
	case strings.HasPrefix(name, typed):
		return 1, true
	case holdsAll(name, words):
		return 2, true
	}
	return 3, holdsAll(name+" "+c.desc, words)
}

// ranked keeps the matches, the best first, in their order where they match alike.
func ranked(all []command, words []string) []command {
	out := slices.DeleteFunc(all, func(c command) bool { _, ok := rank(c, words); return !ok })
	slices.SortStableFunc(out, func(a, b command) int {
		x, _ := rank(a, words)
		y, _ := rank(b, words)
		return cmp.Compare(x, y)
	})
	return out
}

// commandRows lists the commands, below headings while nothing is typed.
func (m *Model) commandRows(list []command, headed bool, width int) (out []listRow) {
	group := ""
	for _, c := range list {
		if headed && c.group != group {
			group = c.group
			out = append(out, listRow{spans: []span{{" " + group, look.Current().Head}}})
		}
		out = append(out, m.commandRow(c, width)...)
	}
	return out
}

// commandRow is one line of name, description and key, in the narrow view a
// line of name and key and one of the description.
func (m *Model) commandRow(c command, width int) []listRow {
	cut := func(s string, w int) string { return m.method.Truncate(s, max(w, 0), "…") }
	bold, quiet, accent := uv.Style{Attrs: uv.AttrBold}, look.Current().Quiet, look.Current().Accent
	key := cut(c.key, width/2)
	keyWidth := m.method.StringWidth(key)
	if m.narrow() {
		room := width - keyWidth - 3
		return []listRow{
			{id: c.id, spans: []span{{" " + m.pad(cut(c.name, room), room), bold}, {" " + key, accent}}},
			{id: c.id, tail: true, spans: []span{{"   " + cut(c.desc, width-3), quiet}}},
		}
	}
	name := min(commandNameWidth, width/2)
	desc := width - name - keyWidth - 5
	return []listRow{{id: c.id, spans: []span{
		{" " + m.pad(cut(c.name, name), name), bold}, {"  " + m.pad(cut(c.desc, desc), desc), quiet}, {"  " + key, accent},
	}}}
}
