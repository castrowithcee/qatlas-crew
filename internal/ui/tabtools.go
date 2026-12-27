package ui

import (
	"cmp"
	"slices"
	"strconv"

	"charm.land/lipgloss/v2"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// tool is an action of the toolbar of the tab row. Its ID is that of its surface.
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
	tools := m.fittingTools(min(max(width-least, m.method.StringWidth(m.actionsLabel())+2), width), gap)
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

// fittingTools are the tools that room has a place for, if only for their signs. An area does not go before "Actions"
// is down to its sign too.
func (m *Model) fittingTools(room, gap int) []tool {
	tools := m.tools()
	if gap > 0 {
		if i := slices.IndexFunc(tools, func(t tool) bool { return t.target.kind != onArea }); i > 0 {
			tools[i].Gap = true
		}
	}
	icon := m.iconStyles().Icon(look.IconActions)
	for look.LeastWidth(toolActions(tools)) > room {
		worst := 0
		for i, t := range tools {
			if t.drop > tools[worst].drop {
				worst = i
			}
		}
		switch last := &tools[len(tools)-1]; {
		case tools[worst].drop == 0:
			return tools
		case tools[worst].target.kind == onArea && last.Icon == "" && icon != "":
			last.Icon, last.Label = icon, "Actions"
		default:
			tools = slices.Delete(tools, worst, worst+1)
		}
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

// actionsLabel names the button for all actions. Its icon is part of the name, so that this gives way last.
func (m *Model) actionsLabel() string {
	return look.Labeled(m.iconStyles(), "Actions")
}

// tools are the areas and the actions behind them. "Edit prompt" is one only without a status line. Where the row has no
// room, it goes first, then the sign for full screen, then the areas from the last on, then the other signs.
func (m *Model) tools() []tool {
	out := m.areaTools()
	styles := m.iconStyles()
	add := func(id, label, icon string, kind targetKind, drop int) {
		out = append(out, tool{Action: look.Action{ID: id, Label: label, Icon: icon}, target: target{kind: kind}, drop: drop})
	}
	if m.promptButton() && !m.hasStatusLine() {
		add("prompt", "Edit prompt", styles.Icon(look.IconPrompt), onEditPrompt, 200)
	}
	if m.shownArea() != nil {
		label := "With terminal"
		if m.besideWidth() > 0 {
			label = "Full width"
		}
		add("beside", label, styles.Icon(look.IconTerminal), onBeside, 20)
	}
	if m.shownArea() != nil && m.roomForTwo() && (m.paired() || m.partner() != 0) {
		label := "Two areas"
		if m.paired() {
			label = "One area"
		}
		add("stack", label, styles.Icon(look.IconStack), onStack, 25)
	}
	if sp := m.space(); sp != nil && sp.Zoomed && !m.covered() { // the way out of a zoom by mouse
		out = append(out, tool{Action: look.Action{ID: "unzoom", Label: "Unzoom", Icon: styles.Icon(look.IconZoom)},
			target: target{kind: onButton, action: actZoom}})
	}
	add("full", "", cmp.Or(styles.Icon(look.IconZoom), "⤢"), onFull, 150)
	label := m.actionsLabel()
	if m.sideWidth() == 0 && m.mouseSettings().Capture { // no sidebar to hold the menu
		add("menu", "", cmp.Or(styles.Icon(look.IconMenu), "≡"), onMenu, 10)
		label = "Actions"
	}
	// A click on it is taken as one on a part of the status line.
	out = append(out, tool{Action: look.Action{ID: "actions", Label: label},
		target: target{kind: onStatus, action: statusKeys}})
	return out
}

func (m *Model) areaTools() (out []tool) {
	picked, styles := m.pickedAreas(), m.iconStyles()
	for _, i := range m.available() {
		title := m.method.Truncate(clean(m.areas.list[i-1].Title(), false), maxTabName, "…")
		t := tool{Action: look.Action{ID: "area:" + strconv.Itoa(i), Label: title, Icon: styles.Icon(look.ActionIcon(title)),
			Active: slices.Contains(picked, i)}, target: target{kind: onArea, area: i}, drop: 100 + i}
		if _, repos := m.areas.list[i-1].(RepoShower); repos {
			if n := m.openChanges(); n > 0 {
				t.count = strconv.Itoa(n)
				t.Label += " " + t.count
			}
		}
		out = append(out, t)
	}
	return out
}

// openChanges counts the changed files of the space the areas show, 0 if the
// server says nothing about it.
func (m *Model) openChanges() int {
	sp := m.areaSpace()
	if sp == nil {
		return 0
	}
	if info, ok := m.client.Git(sp.ID); ok {
		return info.Files
	}
	sum, _ := m.client.Folder(sp.ID)
	return sum.Files
}
