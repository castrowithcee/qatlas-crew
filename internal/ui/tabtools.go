package ui

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// wantedTabRoom is what the toolbar gives up names for, where tabs need it: the arrows of an overflowing row, the
// button for a new tab and a tab of the least width.
const wantedTabRoom = 20

// areaIcons stand before the names of the areas, and alone where the row has no room for those.
var areaIcons = map[string]tui.IconName{"Overview": look.IconOverview, "Files": look.IconFiles, "Git": look.IconGit}

// toolIcons are all icons of the toolbar.
var toolIcons = []tui.IconName{look.IconOverview, look.IconFiles, look.IconGit, look.IconTerminal, look.IconSplit,
	look.IconStack, look.IconPrompt, look.IconActions}

// listIcons are all icons in the rows of a list.
var listIcons = append(slices.Clone(toolIcons), look.IconText, look.IconCode)

// tool is an action of the toolbar of the tab row. Its ID is that of its surface.
type tool struct {
	look.Action
	target target
	count  string // at the end of its label
	drop   int    // the higher, the sooner it goes where the row has no room; 0 never
}

// toolItems lays out the toolbar at the right end of a tab row of width cells, x counted from its own start, and
// returns the cells it takes. It leaves the tabs their least room, as far as "Actions" allows, and gives up names, but
// no action, to leave them what they ask for.
func (m *Model) toolItems(width, gap int) ([]barItem, int) {
	tools := m.tools()
	if gap > 0 {
		if i := slices.IndexFunc(tools, func(t tool) bool { return t.target.kind != onArea }); i > 0 {
			tools[i].Gap = true
		}
	}
	least := m.method.StringWidth(m.actionsLabel()) + 2
	room := min(max(width-minTabRoom, least), width)
	for {
		lines, targets := look.Toolbar(room, toolActions(tools))
		worst := 0
		for i, t := range tools {
			if t.drop > tools[worst].drop {
				worst = i
			}
		}
		if len(lines) > 1 && tools[worst].drop > 0 {
			tools = slices.Delete(tools, worst, worst+1)
			continue
		}
		if less := width - m.tabRoom(gap); less < room {
			if short, at := look.Toolbar(less, toolActions(tools)); len(short) == 1 && less >= least {
				lines, targets = short, at
			}
		}
		out := make([]barItem, len(targets))
		for i, at := range targets {
			t := tools[i]
			out[i] = barItem{id: t.ID, target: t.target, x: at.Rect.X, w: at.Rect.Width}
			if t.count != "" && out[i].w == m.method.StringWidth(t.Icon+" "+t.Label)+2 {
				out[i].count = t.count
			}
		}
		if len(out) == 0 {
			return nil, 0
		}
		out[0].tools = lines[0]
		return out, lipgloss.Width(lines[0])
	}
}

func toolActions(tools []tool) []look.Action {
	out := make([]look.Action, len(tools))
	for i, t := range tools {
		out[i] = t.Action
	}
	return out
}

// actionsLabel names the button for all actions. Its icon is part of the name, so that it never gives way.
func (m *Model) actionsLabel() string {
	return strings.TrimSpace(m.iconStyles().Icon(look.IconActions) + " Actions")
}

// tools are the areas and the actions behind them. Where the row has no room, "Edit prompt" goes first, then
// "Split", then the areas from the last on, then the other signs.
func (m *Model) tools() []tool {
	out := m.areaTools()
	styles := m.iconStyles()
	add := func(id, label, icon string, kind targetKind, drop int) {
		out = append(out, tool{Action: look.Action{ID: id, Label: label, Icon: icon}, target: target{kind: kind}, drop: drop})
	}
	if !m.covered() && m.offersPrompt() {
		add("prompt", "Edit prompt", styles.Icon(look.IconPrompt), onEditPrompt, 200)
	}
	if !m.covered() {
		add("splitpane", "Split", styles.Icon(look.IconSplit), onSplitButton, 190)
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
	add("full", "⤢", "", onFull, 30)
	label := m.actionsLabel()
	if m.sideWidth() == 0 && m.mouseSettings().Capture { // no sidebar to hold the menu
		add("menu", cmp.Or(styles.Icon(look.IconActions), "≡"), "", onMenu, 10)
		label = "Actions"
	}
	// A click on it is taken as one on a part of the status line.
	out = append(out, tool{Action: look.Action{ID: "actions", Label: label},
		target: target{kind: onStatus, action: statusKeys}})
	return out
}

// tabRoom is the room the tabs of the space ask for, at least minTabRoom and at most wantedTabRoom.
func (m *Model) tabRoom(gap int) int {
	need := newWidth
	if sp, current := m.client.Tab(); sp != nil {
		for _, t := range sp.Tabs {
			need += m.tabWidth(sp, t, t == current) + gap
		}
	}
	return min(max(need, minTabRoom), wantedTabRoom)
}

func (m *Model) areaTools() (out []tool) {
	picked, styles := m.pickedAreas(), m.iconStyles()
	for _, i := range m.available() {
		title := m.method.Truncate(clean(m.areas.list[i-1].Title(), false), maxTabName, "…")
		t := tool{Action: look.Action{ID: "area:" + strconv.Itoa(i), Label: title, Icon: styles.Icon(areaIcons[title]),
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
