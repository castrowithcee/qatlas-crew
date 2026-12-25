package ui

import (
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// ActionLister is an area that names what can be done in it now.
type ActionLister interface {
	Area
	// Actions are those of its bar. Their keys do them.
	Actions() []look.Action
	// Typing reports that a text is typed into it, so that no key stands for
	// something else.
	Typing() bool
}

// command is an entry of the list of actions.
type command struct {
	id, name, desc, key string
	group               string // the heading it stands under while nothing is typed
	find                bool   // listed only once something is typed
	run                 func(*Model)
}

// commandScope is what was shown when the list opened: what is picked acts on that.
type commandScope struct {
	on    viewed
	pane  state.ID
	area  int // of the open area with the keyboard, 0 for a pane
	areas int // the set of areas
}

const crewGroup = "Crew"

func (m *Model) commandScope() commandScope {
	s := commandScope{on: m.client, pane: m.client.Focused(), areas: m.areas.set}
	if m.prompt != nil {
		s.pane = m.prompt.pane
	} else if m.areaHasKeys() {
		s.area = m.areas.open
	}
	return s
}

// commands lists what can be done, what is about the shown pane or area first.
func (m *Model) commands(s commandScope) []command {
	here, out := "This pane", []command(nil)
	switch {
	case s.area > 0:
		here = m.areas.list[s.area-1].Title()
		out = m.areaCommands(s)
	case s.pane != "" && editsPrompt(m.client.Pane(s.pane).Agent):
		out = []command{{id: "prompt", name: "Edit prompt", desc: "In the editor of Crew", key: m.promptKey(),
			group: here, run: func(m *Model) { m.openPrompt(s.pane, nil) }}}
	}
	var pane, crew []command
	for _, a := range config.Actions {
		list := m.actionCommands(s, a)
		if a.Group == config.Panes && s.area == 0 {
			for i := range list {
				list[i].group = here
			}
			pane = append(pane, list...)
		} else {
			crew = append(crew, list...)
		}
	}
	out = append(append(out, pane...), m.openAreaCommands()...)
	return append(out, crew...)
}

func (m *Model) areaCommands(s commandScope) (out []command) {
	lister, ok := m.areas.list[s.area-1].(ActionLister)
	if !ok {
		return nil
	}
	for i, a := range lister.Actions() {
		out = append(out, command{id: "area:" + strconv.Itoa(i) + ":" + a.Label, name: a.Label, desc: a.Desc, key: a.Key,
			group: lister.Title(), run: func(m *Model) {
				if m.areas.set == s.areas && m.areas.open == s.area {
					m.client.Ordered(func() { m.toArea(look.Press(a.Key)) })
				}
			}})
	}
	return out
}

func (m *Model) openAreaCommands() (out []command) {
	for _, i := range m.available() {
		title := clean(m.areas.list[i-1].Title(), false)
		out = append(out, command{id: "open:" + strconv.Itoa(i), name: title, desc: "Open the area", group: crewGroup,
			run: func(m *Model) { m.openArea(i) }})
	}
	return out
}

// actionCommands are the entries of an action: one, or one for each thing a
// number could stand for.
func (m *Model) actionCommands(s commandScope, a config.Action) []command {
	one := command{id: "do:" + a.Name, name: a.Help, desc: a.Desc, key: m.boundKey(a.Name, 0), group: crewGroup,
		run: func(m *Model) { m.runAction(s, config.Target{Action: a.Name}) }}
	switch {
	case a.Navigate:
		one.run = func(m *Model) { m.runNavigate(a.Name) }
	case a.Indexed:
		var out []command
		for i, name := range m.numbered(a.Name) {
			n, c := i+1, one
			c.id, c.name, c.desc, c.find = one.id+":"+strconv.Itoa(n), name, a.Help+" · "+strconv.Itoa(n), true
			c.key = m.boundKey(a.Name, n)
			c.run = func(m *Model) { m.runAction(s, config.Target{Action: a.Name, Index: n}) }
			out = append(out, c)
		}
		return out
	}
	return []command{one}
}

// numbered names what the numbers of an indexed action stand for, from 1.
func (m *Model) numbered(action string) (out []string) {
	switch action {
	case "switch_tab":
		if sp, _ := m.client.Tab(); sp != nil {
			for _, t := range sp.Tabs {
				out = append(out, "Tab "+clean(TabName(sp, t), false))
			}
		}
	case "switch_workspace":
		for _, ref := range m.allSpaces() {
			spaces := ref.view.c.Spaces()
			if i := slices.IndexFunc(spaces, func(sp *state.Space) bool { return sp.ID == ref.id }); i >= 0 {
				out = append(out, clean(spaces[i].Name, false))
			}
		}
	case "focus_agent":
		for _, e := range m.agentEntries() {
			out = append(out, clean(e.info.Agent+" in "+e.space.Name, false))
		}
	}
	return out
}

// runAction does an action on the pane the list was opened over.
func (m *Model) runAction(s commandScope, t config.Target) {
	if s.area == 0 && s.pane != "" {
		m.focusPane(s.pane)
	}
	m.perform(t)
}

// runNavigate does what a key of navigate mode does, which it starts.
func (m *Model) runNavigate(action string) {
	m.client.Ordered(func() {
		if _, tab := m.client.Tab(); tab == nil || m.away() {
			return
		}
		m.startNavigate()
		switch action {
		case "navigate_workspace_up":
			m.movePreview(-1)
		case "navigate_workspace_down":
			m.movePreview(1)
		default:
			m.navigatePane("", action)
		}
	})
}

// boundKey is the shortest key of an action, one that works alone before one
// after the prefix, "" for none.
func (m *Model) boundKey(action string, index int) string {
	keys, best := m.keymap(), config.Bound{}
	for _, b := range slices.Concat(keys.Bound, keys.Navigate) {
		if b.Action != action || b.Index != index {
			continue
		}
		if best.Key == "" || best.Prefix && !b.Prefix || best.Prefix == b.Prefix && len(b.Key) < len(best.Key) {
			best = b
		}
	}
	if best.Key == "" {
		return ""
	}
	return keyLabel(keys, best.Key, best.Prefix)
}
