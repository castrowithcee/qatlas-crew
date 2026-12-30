package ui

import (
	"slices"
	"strconv"

	"charm.land/lipgloss/v2"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// tool is an action of the toolbar at the upper right. Its ID is that of its surface.
type tool struct {
	look.Action
	target target
	count  string // at the end of its label
	drop   int    // the higher, the sooner it goes where the row has no room; 0 never
}

// toolItems lays out the toolbar at the right end of a tab row of width cells, x counted from its own start, and
// returns the cells it takes. need is what the tabs ask for, for which names go, the last one first, and least what they
// get in any case.
func (m *Model) toolItems(width, gap, need, least int) ([]barItem, int) {
	tools := m.fittingTools(min(max(width-least, 0), width), gap)
	actions := toolActions(tools)
	lines, targets := look.Toolbar(max(width-need, min(look.LeastWidth(actions), width)), actions)
	var out []barItem
	for i, at := range targets {
		if at.Rect.Y > 0 { // the row is too narrow for what never goes
			break
		}
		t := tools[i]
		it := barItem{id: t.ID, target: t.target, x: at.Rect.X, w: at.Rect.Width}
		if t.count != "" && it.w == m.method.StringWidth(t.Icon+" "+t.Label)+2 {
			it.count = t.count
		}
		out = append(out, it)
	}
	if len(out) == 0 {
		return nil, 0
	}
	out[0].tools = lines[0]
	return out, lipgloss.Width(lines[0])
}

// fittingTools are the tools that room has a place for, if only for their signs.
func (m *Model) fittingTools(room, gap int) []tool {
	tools := m.tools()
	if gap > 0 {
		if i := slices.IndexFunc(tools, func(t tool) bool { return t.target.kind != onArea }); i > 0 {
			tools[i].Gap = true
		}
	}
	for look.LeastWidth(toolActions(tools)) > room {
		worst := 0
		for i, t := range tools {
			if t.drop > tools[worst].drop {
				worst = i
			}
		}
		if tools[worst].drop == 0 {
			return tools
		}
		tools = slices.Delete(tools, worst, worst+1)
	}
	return tools
}

func toolActions(tools []tool) []look.Action {
	out := make([]look.Action, len(tools))
	for i, t := range tools {
		out[i] = t.Action
	}
	return out
}

// tools are the areas and the actions behind them. "Edit prompt" is one only without a status line. Where the row has no
// room, it goes first, then the areas from the last on.
func (m *Model) tools() []tool {
	out := m.areaTools()
	styles := m.iconStyles()
	if m.promptButton() && !m.hasStatusLine() {
		out = append(out, tool{Action: look.Action{ID: "prompt", Label: "Edit prompt", Icon: styles.Icon(look.IconPrompt)},
			target: target{kind: onEditPrompt}, drop: 200})
	}
	if sp := m.space(); sp != nil && sp.Zoomed { // the way out of a zoom by mouse
		out = append(out, tool{Action: look.Action{ID: "unzoom", Label: "Unzoom", Icon: styles.Icon(look.IconZoom)},
			target: target{kind: onButton, action: actZoom}})
	}
	return out
}

func (m *Model) areaTools() (out []tool) {
	styles := m.iconStyles()
	for i, kind := range m.offered() {
		title := kindTitle(kind)
		t := tool{Action: look.Action{ID: "area:" + string(kind), Label: title, Icon: styles.Icon(look.ActionIcon(title)),
			Active: m.viewShows(kind)}, target: target{kind: onArea, action: string(kind)}, drop: 101 + i}
		if kind == state.KindGit {
			if n := m.openChanges(); n > 0 {
				t.count = strconv.Itoa(n)
				t.Label += " " + t.count
			}
		}
		out = append(out, t)
	}
	return out
}

// openChanges counts the changed files of the folder in view, 0 if the server says
// nothing about it.
func (m *Model) openChanges() int {
	_, files := m.gitHead()
	return files
}
