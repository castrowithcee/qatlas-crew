// The window follows the navigator of herdr
// (src/client/shell/aggregate_navigation.rs and overlay_input.rs), Copyright
// herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package ui

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The prefixes of the ids of the rows.
const (
	gotoSpace = "s:"
	gotoPane  = "p:"
)

// gotoFilters are the statuses the list can be narrowed to, all first.
var gotoFilters = []struct{ status, label string }{
	{"", "all"}, {api.AgentBlocked, "waiting"}, {api.AgentDone, "done"},
	{api.AgentWorking, "working"}, {api.AgentIdle, "idle"},
}

// showGoTo opens the search over all spaces and tabs, on the active one.
func (m *Model) showGoTo() {
	var at state.ID
	if _, tab := m.client.Tab(); tab != nil {
		at = cmp.Or(tab.Terminal(), tab.Key())
	}
	list := &searchList{
		title: "Go to", hint: "Search space, branch, folder or agent",
		rows:   (*Model).gotoRows,
		chosen: gotoPane + string(m.foldID(at)),
		buttons: []listButton{
			{key: "enter", main: true, run: func(m *Model, s *searchList, id string) { m.goTo(s, id) }},
			{key: "tab", free: true, run: func(m *Model, s *searchList, _ string) { s.filter(m, s.only+1) }},
		},
	}
	for _, f := range gotoFilters {
		list.filters = append(list.filters, f.label)
	}
	m.show(list)
}

// goTo closes the list and shows the space or tab of a row. It does nothing
// for a row that is not listed any more.
func (m *Model) goTo(s *searchList, id string) {
	if s.chosenRow(s.layout(m).rows) < 0 {
		return
	}
	m.closePopup()
	m.client.Ordered(func() {
		if key, ok := strings.CutPrefix(id, gotoPane); ok {
			m.showTab(splitKey(state.ID(key)))
			return
		}
		machine, space := splitKey(state.ID(strings.TrimPrefix(id, gotoSpace)))
		if v, ok := m.viewOf(machine); ok && slices.ContainsFunc(v.c.Spaces(), func(sp *state.Space) bool { return sp.ID == space }) {
			m.openSpace(machine, space)
		}
	})
}

// showTab goes to the tab with the state.Tab.Key on a machine, if it is still there.
func (m *Model) showTab(machine string, key state.ID) {
	if machine == m.machine.now.ID {
		m.focusKey(key)
	} else if v, ok := m.viewOf(machine); ok && holdsKey(v.c.Spaces(), key) {
		m.showMachine(machine, destination{pane: key})
	}
}

func holdsKey(spaces []*state.Space, id state.ID) bool {
	return slices.ContainsFunc(spaces, func(sp *state.Space) bool {
		return slices.ContainsFunc(sp.Tabs, func(t *state.Tab) bool { return t.Key() == id })
	})
}

// gotoRows lists the tabs that hold all words and have the status of the
// filter, below their spaces and, with several machines, their machine. A match
// of the space shows all its tabs.
func (m *Model) gotoRows(words []string, only, width int) []listRow {
	status := gotoFilters[only].status
	var out []listRow
	for _, v := range m.views() {
		var rows []listRow
		for _, sp := range v.c.Spaces() {
			rows = append(rows, m.gotoSpaceRows(v, sp, words, status, width)...)
		}
		if len(rows) > 0 && m.grouped() {
			mark, style := hostWords(v.Machine)
			out = append(out, listRow{head: true, spans: []span{
				{machineName(v.Machine), look.Current().Head}, {"  " + mark, style},
			}})
		}
		out = append(out, rows...)
	}
	return out
}

func (m *Model) gotoSpaceRows(v *machineView, sp *state.Space, words []string, status string, width int) []listRow {
	branch, about := gotoAbout(v.c, sp)
	head := strings.Join([]string{sp.Host, sp.Name, branch}, " ")
	if m.grouped() {
		head = machineName(v.Machine) + " " + head
	}
	spaceHit := holdsAll(clean(head, false), words)
	var panes []listRow
	for _, t := range sp.Tabs {
		if t.Kind == state.KindMirror { // it is listed where it is
			continue
		}
		info := v.c.Pane(t.Pane.ID)
		if t.Kind != state.KindTerminal {
			info = api.Pane{Dir: t.Dir}
		}
		if status != "" && info.AgentStatus != status {
			continue
		}
		if spaceHit || holdsAll(clean(head+" "+m.gotoText(v, sp, t, info), false), words) {
			panes = append(panes, m.gotoPaneRow(v, sp, t, info, width))
		}
	}
	row := listRow{head: true, spans: []span{
		{" " + clean(sp.Name, false), uv.Style{Attrs: uv.AttrBold}},
		{"  " + clean(about, false), look.Current().Quiet},
	}}
	if spaceHit && status == "" {
		row.id = gotoSpace + string(scopedID(v.ID, sp.ID))
	} else if len(panes) == 0 {
		return nil
	}
	return append([]listRow{row}, panes...)
}

// gotoAbout is the branch of a space, and what stands behind its name: the
// branch or the number of repositories.
func gotoAbout(c *client.Client, sp *state.Space) (branch, about string) {
	if git, ok := c.Git(sp.ID); ok {
		return git.Branch, git.Branch
	}
	if sum, ok := c.Folder(sp.ID); ok {
		return "", strconv.Itoa(sum.Repos) + " repos"
	}
	return "", ""
}

// dirOf shortens a folder, which only for the machine that shows can be told
// from its home.
func (m *Model) dirOf(v *machineView, dir string) string {
	if v.ID != m.machine.now.ID {
		return dir
	}
	return m.tilde(dir)
}

// gotoText is what the search looks at for a tab beside its space.
func (m *Model) gotoText(v *machineView, sp *state.Space, t *state.Tab, info api.Pane) string {
	text := []string{m.tabName(v.c, sp, t), programName(t, info), info.Dir, m.dirOf(v, info.Dir), info.Title, t.Pane.Name}
	if g := groupOf(sp, t); g != nil {
		text = append(text, g.Name, g.Branch, g.Path)
	}
	return strings.Join(text, " ")
}

// programName is what runs in a tab, "" for one without a terminal.
func programName(t *state.Tab, info api.Pane) string {
	if info.Agent == "" && t.Kind == state.KindTerminal {
		return "shell"
	}
	return info.Agent
}

func groupOf(sp *state.Space, t *state.Tab) *state.Group {
	for _, g := range sp.Groups {
		if g.ID == t.Group {
			return g
		}
	}
	return nil
}

// gotoPaneRow is the line of a tab. A folder that is too long loses its start.
func (m *Model) gotoPaneRow(v *machineView, sp *state.Space, t *state.Tab, info api.Pane, width int) listRow {
	place := m.tabName(v.c, sp, t)
	if g := groupOf(sp, t); g != nil && t.Kind == state.KindTerminal {
		place = clean(g.Name, false) + " · " + place
	}
	var about string
	for _, text := range []string{t.Pane.Name, info.AgentStatus} {
		if text != "" {
			about += clean(text, false) + " · "
		}
	}
	spans := []span{
		{text: "    "}, dot(info.AgentStatus), {text: " " + m.tabIcon(t) + place + "  "},
		{clean(programName(t, info), false), uv.Style{Attrs: uv.AttrBold}},
		{"  " + about, look.Current().Quiet},
	}
	used := 0
	for _, s := range spans {
		used += m.method.StringWidth(s.text)
	}
	dir := clean(m.dirOf(v, info.Dir), false)
	if over := m.method.StringWidth(dir) - max(width-used, 1); over > 0 {
		dir = m.method.TruncateLeft(dir, over+1, "…")
	}
	return listRow{id: gotoPane + string(scopedID(v.ID, t.Key())), spans: append(spans, span{dir, look.Current().Quiet})}
}
