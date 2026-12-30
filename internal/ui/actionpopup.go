package ui

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-kit/snippets/snippetlist"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// actionsKey opens the list of actions everywhere, areaActionsKey in an
	// area that takes no text.
	actionsKey     = "ctrl+space"
	areaActionsKey = ":"

	commandNameWidth = 30
)

// opensActions reports that the key opens the list of actions now. A binding of
// the user for it goes first.
func (m *Model) opensActions(name string) bool {
	if m.pop != nil || m.picker != nil || m.rename != nil {
		return false
	}
	switch {
	case m.isActionsKey(name):
		// A text that is typed has the keys of the user first. Only the default
		// prefix is none that the editor of the prompt needs.
		w := m.prompt()
		return name == actionsKey || m.mode.search == nil && (w == nil || name == config.DefaultPrefix || w.empty())
	case name == areaActionsKey && m.mode.kind == noMode && m.areaHasKeys():
		a := m.activeArea()
		if a == nil {
			return false
		}
		lister, ok := a.Area.(ActionLister)
		return ok && !lister.Typing()
	}
	return false
}

// isActionsKey reports the keys that open the list everywhere, and pressed again
// in the empty list go to the program.
func (m *Model) isActionsKey(name string) bool {
	if m.keymap().IsPrefix(name) {
		return true
	}
	_, bound := m.keymap().Direct(name)
	return name == actionsKey && !bound && name != m.promptKey() &&
		(m.side.ImagePasteKey == nil || name != m.side.ImagePasteKey())
}

// actionsKey opens the list of actions and takes the first key in it.
func (m *Model) actionsKey(k hostKey, name string) bool {
	list, ok := m.pop.(*searchList)
	switch {
	case ok && list.scope != nil:
		return list.input.String() == "" && m.emptyListKey(list, k, name)
	case !m.opensActions(name):
		return false
	case m.stillHeld(k): // since it closed the list
		if !m.swallowed[k.Code] {
			m.typed(k)
		}
		return true
	}
	m.swallowed[k.Code] = true
	m.showActions()
	return true
}

// stillHeld reports a key that was not let go since its press. A Windows console
// reports that as further presses.
func (m *Model) stillHeld(k hostKey) bool {
	return k.IsRepeat || k.record != nil && (m.swallowed[k.Code] || m.leaseOf(k.Code) >= 0)
}

// emptyListKey takes a key while nothing is typed in the list of actions. The
// first one is one after the prefix, for those who have bound it.
func (m *Model) emptyListKey(list *searchList, k hostKey, name string) bool {
	if !list.used {
		if m.stillHeld(k) && m.swallowed[k.Code] {
			return true // still the key that opened it
		}
		if c, ok := m.bound(list.scope, name); ok {
			m.swallowed[k.Code] = true
			m.closePopup()
			m.carryOut(list.scope, func() (command, bool) { return c, true })
			return true
		}
	}
	if !m.isActionsKey(name) {
		return false
	}
	m.closePopup()
	if w := m.prompt(); w != nil && !w.empty() {
		m.swallowed[k.Code] = true // the editor has no use for it
		return true
	}
	delete(m.swallowed, k.Code)
	m.typed(k)
	return true
}

// bound is what a key after the prefix does, else one that works alone.
func (m *Model) bound(s *commandScope, name string) (command, bool) {
	t, ok := m.keymap().Prefixed(name)
	if !ok {
		t, ok = m.keymap().Direct(name)
	}
	switch {
	case ok:
		return command{id: "do:" + t.Action, run: func(m *Model) { m.runAction(*s, t) }}, true
	case name == m.promptKey() && m.editable(*s):
		return m.promptCommand(*s), true
	}
	return command{}, false
}

const actionsTitle = "Actions"

// showActions opens the list of everything that can be done. A mode goes on
// below it.
func (m *Model) showActions() {
	scope := &commandScope{}
	list := &searchList{title: actionsTitle, hint: "What do you want to do?", scope: scope,
		rows: func(m *Model, words []string, _, width int) []listRow {
			return m.commandRows(m.listedCommands(*scope, words), len(words) == 0, width)
		}}
	list.buttons = []listButton{{key: "enter", main: true, run: func(m *Model, s *searchList, id string) {
		if s.chosenRow(s.layout(m).rows) < 0 {
			return
		}
		words := s.words()
		m.closePopup()
		m.carryOut(scope, func() (command, bool) {
			all := m.listedCommands(*scope, words)
			i := slices.IndexFunc(all, func(c command) bool { return c.id == id })
			if i < 0 {
				return command{}, false
			}
			return all[i], true
		})
	}}}
	// What was typed before, such as a split, may still change the focus.
	on, known := m.client, false
	m.client.Ordered(func() {
		if m.client == on {
			*scope, known = m.commandScope(), true
			m.dirty = true
		}
	})
	if !known {
		*scope = m.commandScope()
	}
	m.show(list)
}

// carryOut does a command, once the effect of everything before it is known. In a
// mode it does what a key after the prefix does there.
func (m *Model) carryOut(s *commandScope, find func() (command, bool)) {
	m.client.Ordered(func() {
		c, ok := command{}, false
		if m.client == s.on {
			c, ok = find()
		}
		if !ok {
			return
		}
		mode := m.mode.kind
		if mode == navigateOn && !c.navigate || mode == resizeModeOn && c.id == "do:resize_mode" {
			m.leaveMode()
		}
		if mode == navigateOn && c.id == "do:workspace_picker" || mode == resizeModeOn && c.id == "do:resize_mode" {
			return
		}
		c.run(m)
	})
}

// listedCommands are what the list shows for the words: its two sections without any, else what matches.
func (m *Model) listedCommands(s commandScope, words []string) []command {
	all := m.commands(s)
	if len(words) == 0 {
		return m.sectioned(s, all)
	}
	return ranked(append(all, snippetCommands(s.book, words)...), words)
}

// snippetCommands are the snippets the kit has for the words.
func snippetCommands(b snippetBook, words []string) (out []command) {
	v := b.view(snippetlist.Query{Search: strings.Join(words, " "), System: b.system})
	add := func(listed []snippetlist.Entry) {
		for _, l := range listed {
			e := newSnippetEntry(l)
			first, further := e.summary()
			out = append(out, command{id: e.key(), name: clean(e.Name, false), desc: strings.TrimSpace(first + " " + further),
				kind: "Snippet", icon: e.icon(), found: true, others: !l.Own,
				run: func(m *Model) { m.useSnippet(b, e, false) }})
		}
	}
	add(v.Own)
	for _, name := range b.others() {
		add(ofSource(v.Others, name))
	}
	return out
}

const worstRank = 3

// rank is how well a command matches the words, the lower the better, and
// whether it does. What others wrote comes last.
func rank(c command, words []string) (int, bool) {
	r, ok := match(c, words)
	if c.others {
		r += worstRank + 1
	}
	return r, ok || c.found
}

// match is the rank by the name. First letters go first: "sr" is "Split right".
func match(c command, words []string) (int, bool) {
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
	return worstRank, holdsAll(name+" "+c.desc+" "+c.also, words)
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

// commandRows lists the commands, below headings while nothing is typed, else each with its kind.
func (m *Model) commandRows(list []command, headed bool, width int) (out []listRow) {
	group := ""
	for _, c := range list {
		if headed && c.group != group {
			group = c.group
			out = append(out, listRow{spans: []span{{" " + group, look.Current().Head}}})
		}
		if kind := cmp.Or(c.kind, "Action"); !headed && !strings.HasPrefix(c.desc, kind) {
			c.desc = kind + " · " + c.desc
		}
		out = append(out, m.commandRow(c, width)...)
	}
	return out
}

// iconWidth is the width of the column of icons before the names in a list.
func (m *Model) iconWidth() int {
	return m.method.StringWidth(m.iconStyles().Icon(look.IconActions)) + 1
}

// commandColors tell what is found apart from the actions, whose icons have the accent. The rows name the kind too.
var commandColors = map[string]tui.ElementColor{
	"Space": tui.ElementBlue, "Tab": tui.ElementTurquoise, "Agent": tui.ElementPink, "Setting": tui.ElementOrange,
	"Snippet": tui.ElementViolet,
}

// commandRow is one line of name, description and key, in the narrow view a
// line of name and key and one of the description.
func (m *Model) commandRow(c command, width int) []listRow {
	cut := func(s string, w int) string { return m.method.Truncate(s, max(w, 0), "…") }
	bold, quiet, accent := uv.Style{Attrs: uv.AttrBold}, look.Current().Quiet, look.Current().Accent
	key := cut(c.key, width/2)
	keyWidth := m.method.StringWidth(key)
	styles := m.iconStyles()
	icons := m.iconWidth()
	icon := span{" " + m.pad(styles.Icon(c.icon), icons), accent}
	if kind, ok := commandColors[c.kind]; ok {
		icon.style = look.Current().Element(kind)
	}
	if m.narrow() {
		room := width - keyWidth - icons - 3
		return []listRow{
			{id: c.id, spans: []span{icon, {m.pad(cut(c.name, room), room), bold}, {" " + key, accent}}},
			{id: c.id, tail: true, spans: []span{{strings.Repeat(" ", icons+3) + cut(c.desc, width-icons-3), quiet}}},
		}
	}
	name := min(commandNameWidth, width/2)
	desc := width - name - keyWidth - icons - 5
	return []listRow{{id: c.id, spans: []span{
		icon, {m.pad(cut(c.name, name), name), bold}, {"  " + m.pad(cut(c.desc, desc), desc), quiet}, {"  " + key, accent},
	}}}
}
