// The window follows the navigator of herdr
// (src/client/shell/aggregate_navigation.rs and overlay_input.rs), Copyright
// herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package ui

import (
	"strconv"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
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

// showGoTo opens the search over all spaces and panes, on the focused pane.
func (m *Model) showGoTo() {
	list := &searchList{
		title: "Go to", hint: "Search space, branch, folder or agent",
		rows:   (*Model).gotoRows,
		chosen: gotoPane + string(m.client.Focused()),
		buttons: []listButton{
			{key: "enter", label: "Go", main: true, run: func(m *Model, s *searchList, id string) { m.goTo(s, id) }},
			{key: "tab", label: "Filter", run: func(m *Model, s *searchList, _ string) { s.filter(m, s.only+1) }},
		},
	}
	for _, f := range gotoFilters {
		list.filters = append(list.filters, f.label)
	}
	m.show(list)
}

// goTo closes the list and shows the space or pane of a row. It does nothing
// for a row that is not listed any more.
func (m *Model) goTo(s *searchList, id string) {
	if s.chosenRow(s.layout(m).rows) < 0 {
		return
	}
	m.closePopup()
	m.client.Ordered(func() {
		if pane, ok := strings.CutPrefix(id, gotoPane); ok {
			if _, t := m.paneByID(state.ID(pane)); t != nil {
				m.toTerminal()
				m.focusPane(state.ID(pane))
			}
		} else if space := state.ID(strings.TrimPrefix(id, gotoSpace)); m.spaceByID(space) != nil {
			m.toTerminal()
			m.openEntry(space)
		}
	})
}

// gotoRows lists the panes that hold all words and have the status of the
// filter, below their spaces. A match of the space shows all its panes.
func (m *Model) gotoRows(words []string, only, width int) []listRow {
	status := gotoFilters[only].status
	var out []listRow
	for _, sp := range m.client.Spaces() {
		branch, about := m.gotoAbout(sp)
		head := strings.Join([]string{sp.Host, sp.Name, branch}, " ")
		spaceHit := holdsAll(clean(head, false), words)
		var panes []listRow
		for _, t := range sp.Tabs {
			for _, id := range t.PaneIDs() {
				info := m.client.Pane(id)
				if status != "" && info.AgentStatus != status {
					continue
				}
				if spaceHit || holdsAll(clean(head+" "+m.gotoText(sp, t, info), false), words) {
					panes = append(panes, m.gotoPaneRow(sp, t, info, width))
				}
			}
		}
		if len(panes) == 0 {
			continue
		}
		row := listRow{head: true, spans: []span{
			{" " + clean(sp.Name, false), uv.Style{Attrs: uv.AttrBold}},
			{"  " + clean(about, false), look.Current().Quiet},
		}}
		if spaceHit && status == "" {
			row.id = gotoSpace + string(sp.ID)
		}
		out = append(append(out, row), panes...)
	}
	return out
}

// gotoAbout is the branch of a space, and what stands behind its name: the
// branch or the number of repositories.
func (m *Model) gotoAbout(sp *state.Space) (branch, about string) {
	if git, ok := m.client.Git(sp.ID); ok {
		return git.Branch, git.Branch
	}
	if sum, ok := m.client.Folder(sp.ID); ok {
		return "", strconv.Itoa(sum.Repos) + " repos"
	}
	return "", ""
}

// gotoText is what the search looks at for a pane beside its space.
func (m *Model) gotoText(sp *state.Space, t *state.Tab, info api.Pane) string {
	text := []string{TabName(sp, t), programName(info), info.Dir, m.tilde(info.Dir), info.Title, t.Pane(info.ID).Name}
	if g := groupOf(sp, t); g != nil {
		text = append(text, g.Name, g.Branch, g.Path)
	}
	return strings.Join(text, " ")
}

func programName(info api.Pane) string {
	if info.Agent == "" {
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

// gotoPaneRow is the line of a pane. A folder that is too long loses its start.
func (m *Model) gotoPaneRow(sp *state.Space, t *state.Tab, info api.Pane, width int) listRow {
	place := TabName(sp, t)
	if g := groupOf(sp, t); g != nil {
		place = clean(g.Name, false) + " · " + place
	}
	var about string
	for _, text := range []string{t.Pane(info.ID).Name, info.AgentStatus} {
		if text != "" {
			about += clean(text, false) + " · "
		}
	}
	spans := []span{
		{text: "    "}, dot(info.AgentStatus), {text: " " + place + "  "},
		{clean(programName(info), false), uv.Style{Attrs: uv.AttrBold}},
		{"  " + about, look.Current().Quiet},
	}
	used := 0
	for _, s := range spans {
		used += m.method.StringWidth(s.text)
	}
	dir := clean(m.tilde(info.Dir), false)
	if over := m.method.StringWidth(dir) - max(width-used, 1); over > 0 {
		dir = m.method.TruncateLeft(dir, over+1, "…")
	}
	return listRow{id: gotoPane + string(info.ID), spans: append(spans, span{dir, look.Current().Quiet})}
}
