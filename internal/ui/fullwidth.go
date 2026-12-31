package ui

import (
	"cmp"
	"maps"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// withTerminal names the way back from full width.
const withTerminal = "With terminal"

// large reports that a view shows in full width. It ends with the keyboard of the view, so that every tab the user goes
// to comes into sight.
func (m *Model) large() bool { return m.dock.large && m.viewWithKeys() != "" }

// fitsBoth reports that there is room for the groups and the second sidebar beside each other. Without it a view covers
// the groups anyway.
func (m *Model) fitsBoth() bool {
	return !m.narrow() && m.side.Dock.size(m.mainRoom()) > 0
}

// opensLarge reports that a view that is not open was last closed in full width in this space.
func (m *Model) opensLarge(kind state.Kind) bool {
	sp := m.space()
	return sp != nil && !m.side.Dock.holds(kind) && slices.Contains(m.side.Dock.Large[m.foldID(sp.ID)], kind)
}

// largeViews are the views that showed in full width when their space or worktree group was left. at is the one that
// shows, and back the one the user is on the way to as a whole, not to a tab or pane of it.
type largeViews struct {
	left     map[state.ID]state.Kind
	at, back state.ID
}

// noteLarge takes down for the space that is left whether a view shows there in full width.
func (m *Model) noteLarge() {
	switch at := m.larges.at; {
	case at == "":
	case m.dock.large && m.dock.keys != "":
		if m.larges.left == nil {
			m.larges.left = map[state.ID]state.Kind{}
		}
		m.larges.left[at] = m.dock.keys
	default:
		delete(m.larges.left, at)
	}
	m.larges.at = ""
}

// followLarge brings a view back to full width when the user returns to the space they left like that.
func (m *Model) followLarge() {
	_, tab := m.client.Tab()
	key, back := m.foldID(m.currentEntry()), m.larges.back
	if key == m.larges.at && key == back {
		m.larges.back = "" // it never left
	}
	if tab == nil || m.machine.heading != nil || key == m.larges.at || back != "" && back != key {
		return // not there yet, or still there
	}
	m.noteLarge()
	m.larges.at, m.larges.back = key, ""
	kind := m.larges.left[key]
	if back == "" || m.full || !m.side.Dock.holds(kind) || !m.fitsBoth() {
		return
	}
	m.side.Dock.open(kind, "")
	m.side.save()
	m.dock = dockState{keys: kind, over: tab.ID, large: true, beside: true}
}

// leaveViewFor gives the keyboard to a tab. On the way to another space or group the view goes with the active tab, once
// its size is noted.
func (m *Model) leaveViewFor(sp *state.Space, tab *state.Tab) {
	m.larges.back = ""
	if tab == nil || m.entryOf(sp, tab) == m.currentEntry() {
		m.leaveView()
	}
}

// toggleFullWidth shows the view with the keyboard over the whole space or beside the groups again. From a terminal it
// takes the view that is open.
func (m *Model) toggleFullWidth() {
	k := m.viewWithKeys()
	switch {
	case m.narrow():
		m.hintRefused("This window shows one thing at a time")
		return
	case k != "" && !m.fitsBoth():
		m.leaveView()
		return
	case k == kindPrompt:
		m.hintRefused("The prompt has no full width, its layout \"Large\" covers the agent")
		return
	case k == "":
		if k = m.side.Dock.leadArea(); k == "" {
			m.hintRefused("Open Overview, Files or Git first")
			return
		}
		m.openArea(k)
	}
	m.dock.large, m.dock.beside = !m.dock.large, true
	m.relayout()
}

// spaceRow is the row over a view that covers the groups: the tabs of all of them.
func (m *Model) spaceRow(main Rect) group {
	_, tab := m.client.Tab()
	row := main
	row.Height = min(row.Height, 1)
	return group{tab: tab, row: row, first: true, last: true, tabs: row.Width, all: true}
}

// sizeButton changes the size of a view. The way back has its name, for it is what leads to the terminals.
func (m *Model) sizeButton(kind state.Kind) barItem {
	text := cmp.Or(m.iconStyles().Icon(look.IconLarge), "□")
	name, tip, key := m.actionTip(actFullWidth)
	if m.large() {
		text = look.Labeled(m.iconStyles(), withTerminal)
		name, tip = withTerminal, "Show the terminals again, with this view beside them"
	}
	at := target{kind: onViewSize, action: string(kind), name: name, tip: tip, tipKey: key}
	it := m.barButton("viewsize:"+string(kind), text, at)
	it.icon = true
	return it
}

// dropSizes forgets the sizes of views in spaces that are gone. A machine that is not reached, or whose session is still
// empty, says nothing about its spaces.
func (m *Model) dropSizes() {
	before := len(m.side.Dock.Large)
	maps.DeleteFunc(m.side.Dock.Large, func(key state.ID, _ []state.Kind) bool {
		machine, id := splitKey(key)
		v, ok := m.viewOf(machine)
		if !ok {
			return m.machine.all != nil && m.machine.all.Trouble() == nil
		}
		spaces := v.c.Spaces()
		return len(spaces) > 0 && !slices.ContainsFunc(spaces, func(sp *state.Space) bool { return sp.ID == id })
	})
	if len(m.side.Dock.Large) != before {
		m.side.save()
	}
}

// leadArea is lead without the prompt, which has no full width.
func (d *Dock) leadArea() state.Kind {
	views := d.together("").Views
	if lead := d.lead(); lead != kindPrompt {
		return lead
	}
	if i := slices.IndexFunc(views, func(k state.Kind) bool { return k != kindPrompt }); i >= 0 {
		return views[i]
	}
	return ""
}

func growsView(m *Model, s commandScope) bool {
	return s.view != "" && s.view != kindPrompt && m.fitsBoth() && !m.large()
}

func shrinksView(m *Model, s commandScope) bool { return s.view != "" && m.fitsBoth() && m.large() }
