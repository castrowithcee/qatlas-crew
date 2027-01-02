package ui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// ActionLister is an area that names what can be done in it now.
type ActionLister interface {
	Area
	// Actions are those of its bar, but for one that only opens a menu. One
	// with an ID comes back as an ActionMsg, else its key does it.
	Actions() []look.Action
	// MenuEntries are those of that menu now.
	MenuEntries() []MenuEntry
	// Typing reports that a text is typed into it, so that no key stands for
	// something else.
	Typing() bool
}

// ActionMsg tells an area to do the action with that ID.
type ActionMsg struct{ ID string }

// MenuEntry is an entry of a menu of an area.
type MenuEntry struct {
	look.Action
	Msg tea.Msg // as that of its Choice
}

// MenuEntries describes the choices of a menu with describe.
func MenuEntries(choices []Choice, describe func(look.Action) look.Action) []MenuEntry {
	var out []MenuEntry
	for _, c := range choices {
		if c.Label != "" {
			out = append(out, MenuEntry{describe(look.Action{Label: strings.TrimSuffix(c.Label, "...")}), c.Msg})
		}
	}
	return out
}

// command is an entry of the list of actions.
type command struct {
	id, name, desc, key string
	also                string // more words that find it
	kind                string // named while something is typed, "" for an action
	group               string // the heading it stands under while nothing is typed
	here                bool   // about what shows, always under "Here"
	navigate            bool   // a key of navigate mode
	icon                tui.IconName
	found               bool // the search of the snippets has found it
	others              bool // from others, listed after all else
	run                 func(*Model)
}

// commandScope is what was shown when the list opened: what is picked acts on that.
type commandScope struct {
	on      viewed
	pane    state.ID
	agent   state.ID   // whose prompt can be edited, "" for none
	mirror  state.ID   // the tab it was seen in, if that is a mirror
	area    *areaTab   // that has the keyboard, nil for a pane
	view    state.Kind // of the second sidebar that has it, "" for none
	actions []command  // of that area
	book    snippetBook
	// settings are read once, when the list opens.
	settings []command
}

func (m *Model) commandScope() commandScope {
	s := commandScope{on: m.client, pane: m.keyPane(), area: m.activeArea(), view: m.viewInUse(),
		settings: m.settingCommands()}
	if m.promptButton() {
		s.agent = m.client.Focused()
	}
	if s.view == "" && !m.inFiles() {
		s.mirror = m.mirror()
	}
	if s.area != nil {
		s.actions = m.areaCommands(s.area)
	}
	if pane := m.terminal(); pane != "" && !m.inFiles() {
		s.book = m.readSnippets(pane)
	}
	return s
}

// commands lists all that can be done but for the snippets, what is about the shown pane or area first.
func (m *Model) commands(s commandScope) []command {
	out := slices.Clone(s.actions)
	if m.editable(s) {
		out = append(out, m.promptCommand(s))
		if w := m.prompt(); w != nil && w.stays {
			out = append(out, handCommand(w))
		}
	}
	out = append(out, m.filesCommands()...)
	for _, a := range config.Actions {
		if a.Name == actSession && m.side.Sessions == nil ||
			slices.ContainsFunc(s.actions, func(c command) bool { return c.name == a.Help }) || // the area has it too
			!m.offers(&a) {
			continue
		}
		out = append(out, m.actionCommands(s, a)...)
	}
	out = append(append(out, m.ownCommands(s)...), m.openAreaCommands()...)
	out = append(out, m.largeCommands()...)
	out = append(out, m.generateCommands(s)...)
	if s.view != "" {
		out = append(out, m.closeViewCommand(s))
	}
	out = append(append(out, m.previewCommands(s)...), m.tabCommands()...)
	return append(out, s.settings...)
}

// editable reports that the active tab still has the agent that the button "Edit prompt" was for, whatever has the
// keyboard.
func (m *Model) editable(s commandScope) bool {
	return s.agent != "" && editsPrompt(m.client.Pane(s.agent).Agent)
}

func (m *Model) promptCommand(s commandScope) command {
	return command{id: "prompt", name: "Edit prompt", desc: "In the editor of Crew", key: m.promptKey(),
		icon: look.ActionIcon("Edit prompt"), here: true, run: func(m *Model) { m.openPrompt(s.agent, nil) }}
}

// handCommand gives the keyboard from a line that stays to its agent.
func handCommand(w *promptWindow) command {
	const name = "Type in the agent"
	return command{id: "prompt_agent", name: name, desc: "It gets every key, until you edit the prompt",
		icon: look.ActionIcon(name), here: true, run: func(m *Model) { m.handToAgent(w) }}
}

// areaCommands are what the area with the keyboard names now: its actions, then the entries
// of the menu about what is marked in it.
func (m *Model) areaCommands(area *areaTab) (out []command) {
	lister, ok := area.Area.(ActionLister)
	if !ok {
		return nil
	}
	add := func(a look.Action, run func(*Model)) {
		if slices.ContainsFunc(out, func(c command) bool { return c.name == a.Label }) {
			return
		}
		var icon tui.IconName
		if !a.Answer {
			icon = look.ActionIcon(a.Label)
		}
		out = append(out, command{id: "area:" + a.Label, name: a.Label, desc: a.Desc, key: a.Key, here: true,
			icon: icon, run: func(m *Model) {
				if m.activeArea() == area {
					run(m)
				}
			}})
	}
	for _, a := range lister.Actions() {
		var msg tea.Msg = ActionMsg{a.ID}
		if a.ID == "" { // else it may have no key
			msg = look.Press(a.Key)
		}
		add(a, func(m *Model) { m.toArea(msg) })
	}
	host := areaHost{m, area}
	for _, e := range lister.MenuEntries() {
		add(e.Action, host.sending(e.Msg))
	}
	return out
}

// closeViewCommand stands in place of the one that closes a tab.
func (m *Model) closeViewCommand(s commandScope) command {
	return command{id: "view:close", name: "Close the view", desc: kindTitle(s.view) + " in the right sidebar",
		key: m.boundKey("close_tab", 0), icon: look.ActionIcon("Close the view"),
		run: func(m *Model) { m.runAction(s, config.Target{Action: "close_tab"}) }}
}

func (m *Model) openAreaCommands() (out []command) {
	for _, kind := range m.offered() {
		title := kindTitle(kind)
		out = append(out, command{id: "open:" + string(kind), name: title, desc: areaTips[title], icon: look.ActionIcon(title),
			run: func(m *Model) { m.openArea(kind) }})
	}
	return out
}

// ownCommands are those of the settings file.
func (m *Model) ownCommands(s commandScope) (out []command) {
	keys := m.keymap()
	for i, c := range keys.Commands {
		one := command{id: "own:" + strconv.Itoa(i+1) + ":" + c.Command, name: clean(commandLabel(c), false),
			desc: "Your command", kind: "Your command", key: keyLabel(keys, c.Key, c.Prefix),
			run: func(m *Model) { m.runAction(s, config.Target{Action: config.CommandAction, Index: i + 1}) }}
		if c.Description != "" {
			one.desc = clean(c.Command, false)
		}
		out = append(out, one)
	}
	return out
}

// numberedKinds is what the numbers of an indexed action stand for.
var numberedKinds = map[string]string{"switch_tab": "Tab", "switch_workspace": "Space", "focus_agent": "Agent"}

// actionCommands are the entries of an action: one, or one for each thing a
// number could stand for.
func (m *Model) actionCommands(s commandScope, a config.Action) []command {
	one := command{id: "do:" + a.Name, name: a.Help, desc: a.Desc, also: a.Also, key: m.boundKey(a.Name, 0),
		icon: look.ActionIcon(a.Help),
		run:  func(m *Model) { m.runAction(s, config.Target{Action: a.Name}) }}
	switch {
	case a.Navigate:
		one.navigate, one.run = true, func(m *Model) { m.runNavigate(a.Name) }
	case a.Indexed:
		var out []command
		for i, name := range m.numbered(a.Name) {
			n, c := i+1, one
			c.id, c.name, c.desc = one.id+":"+strconv.Itoa(n), name, a.Help+" · "+strconv.Itoa(n)
			c.kind = numberedKinds[a.Name]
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
				out = append(out, "Tab "+clean(m.tabName(m.client.Client, sp, t), false))
			}
		}
	case "switch_workspace":
		for _, p := range m.listed() {
			out = append(out, clean(p.space.Name, false))
		}
	case "focus_agent":
		for _, e := range m.agentEntries() {
			out = append(out, clean(e.info.Agent+" in "+e.space.Name, false))
		}
	}
	return out
}

// runAction does an action on the pane the list was opened over. If that has
// gone it does none that is about spaces, tabs or panes.
func (m *Model) runAction(s commandScope, t config.Target) {
	_, tab := m.paneByID(s.pane)
	switch _, seen := m.tab(s.mirror); {
	case m.away():
	case seen != nil:
		m.selectTab(s.mirror)
	case tab != nil && s.mirror == "" && s.view == "": // without its mirror the pane is not what the user meant
		m.goToPane(s.pane)
	}
	m.client.Ordered(func() {
		if !m.stillAt(s) && !config.IsGlobal(t.Action) {
			m.hintRefused("Not done: the pane has changed")
			return
		}
		m.perform(t)
	})
}

// stillAt reports that the same pane, area or view as in s has the keyboard.
func (m *Model) stillAt(s commandScope) bool {
	return m.keyPane() == s.pane && m.viewInUse() == s.view && m.activeArea() == s.area &&
		(s.view != "" || m.inFiles() || m.mirror() == s.mirror)
}

// runNavigate does what a key of navigate mode does, which it starts.
func (m *Model) runNavigate(action string) {
	if _, tab := m.client.Tab(); tab == nil || m.away() {
		return
	}
	if m.mode.kind != navigateOn {
		m.startNavigate()
	}
	switch action {
	case "navigate_workspace_up":
		m.movePreview(-1)
	case "navigate_workspace_down":
		m.movePreview(1)
	default:
		m.navigatePane("", action)
	}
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
