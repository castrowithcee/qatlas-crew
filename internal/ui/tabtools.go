package ui

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// tool is an action of the toolbar at the upper right. Its ID is that of its surface.
type tool struct {
	look.Action
	target target
	count  string // at the end of its label
}

// toolItems lays out the toolbar at the right end of a tab row of width cells, x counted from its own start, and
// returns the cells it takes. need is what the tabs ask for, for which names go, the last one first. The tools come
// before the tabs: without them no click does what they do.
func (m *Model) toolItems(width, gap, need int) ([]barItem, int) {
	tools := m.tools()
	if gap > 0 {
		if i := slices.IndexFunc(tools, func(t tool) bool { return t.target.kind != onArea }); i > 0 {
			tools[i].Gap = true
		}
	}
	actions := toolActions(tools)
	lines, targets := look.Toolbar(max(width-need, min(look.LeastWidth(actions), width)), actions)
	var out []barItem
	for i, at := range targets {
		if at.Rect.Y > 0 { // the row is too narrow for what never goes
			break
		}
		t := tools[i]
		it := barItem{id: t.ID, target: t.target, x: at.Rect.X, w: at.Rect.Width}
		if t.count != "" && it.w == m.method.StringWidth(cmp.Or(t.Icon, t.Label))+2 {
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

func toolActions(tools []tool) []look.Action {
	out := make([]look.Action, len(tools))
	for i, t := range tools {
		out[i] = t.Action
	}
	return out
}

// tools are the icons of the views and the actions behind them. "Edit prompt" is one only without a status line.
func (m *Model) tools() []tool {
	out := m.viewTools()
	styles := m.iconStyles()
	if m.promptButton() && !m.hasStatusLine() {
		out = append(out, tool{Action: look.Action{ID: "prompt", Label: "Edit prompt", Icon: styles.Icon(look.IconPrompt)},
			target: target{kind: onEditPrompt}})
	}
	if sp := m.space(); sp != nil && sp.Zoomed { // the way out of a zoom by mouse
		out = append(out, tool{Action: look.Action{ID: "unzoom", Label: "Unzoom", Icon: styles.Icon(look.IconZoom)},
			target: target{kind: onButton, action: actZoom}})
	}
	return out
}

// viewTools are the areas as icons alone, none where the second sidebar or a view shows with a row of its own.
func (m *Model) viewTools() []tool {
	if m.dockSize() > 0 || m.viewWithKeys() != "" {
		return nil
	}
	out := m.areaTools()
	for i := range out {
		t := &out[i]
		if t.Icon != "" { // without icons the name stays
			t.target.tip = iconTip(kindTitle(state.Kind(t.target.action)))
			t.Icon, t.Label = strings.TrimSpace(t.Icon+" "+t.count), ""
		}
	}
	return out
}

// areaTools are the views of the folder in view, each with its name and the number of changes for git.
func (m *Model) areaTools() (out []tool) {
	styles := m.iconStyles()
	for _, kind := range m.offered() {
		title := kindTitle(kind)
		t := tool{Action: look.Action{ID: "area:" + string(kind), Label: title, Icon: styles.Icon(look.ActionIcon(title))},
			target: target{kind: onArea, action: string(kind)}, count: m.viewCount(kind)}
		t.Label = strings.TrimSpace(title + " " + t.count)
		out = append(out, t)
	}
	return out
}

// viewCount is the number at the icon of a view: the changed files for git, "" for none.
func (m *Model) viewCount(kind state.Kind) string {
	if _, files := m.gitHead(); kind == state.KindGit && files > 0 {
		return strconv.Itoa(files)
	}
	return ""
}
