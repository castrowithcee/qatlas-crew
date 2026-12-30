package ui

import (
	"cmp"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// The views of the second sidebar are areas without a tab. The server knows nothing of them.

// dockState is the view that has the keyboard, "" for none, and the tab that was active when it took it. Another active
// tab has the keyboard itself. Where the sidebar has no room beside the groups, and in the narrow view, the view with
// the keyboard shows in their place, and no other does.
type dockState struct {
	keys state.Kind
	over state.ID
	// large says that the view with the keyboard shows in full width, and beside that the sidebar stood beside the groups
	// before. The groups keep the room they had then, so that no program wraps its text anew behind the view.
	large, beside bool
	// follows says that the view opens a tab, which takes the place of over.
	follows bool
}

// parkedViews are the views of a machine that does not show, with the client they know.
type parkedViews struct {
	client *client.Client
	views  []*areaTab
}

// viewFolder is the folder the views are about: that of the space or worktree group of the active tab, or another one
// that a tab there is about.
type viewFolder struct {
	space, group state.ID
	away         bool
	asks         state.ID // names the folder in requests
	dir          string   // "" while it is not known
}

func (f viewFolder) content(kind state.Kind) state.Content {
	if f.away {
		return state.Content{Kind: kind, Dir: f.dir, Away: true}
	}
	return state.Content{Kind: kind}
}

// viewFolder is false without an active tab.
func (m *Model) viewFolder() (viewFolder, bool) {
	sp, t := m.client.Tab()
	if t == nil {
		return viewFolder{}, false
	}
	own := func(group *state.Group) viewFolder {
		if group != nil {
			return viewFolder{space: sp.ID, group: group.ID, asks: group.ID, dir: group.Path}
		}
		return viewFolder{space: sp.ID, asks: sp.ID, dir: m.homeDir(sp)}
	}
	o := m.otherTab(sp, t)
	if o == nil {
		return own(groupOf(sp, t)), true
	}
	at := viewFolder{space: sp.ID, away: true, asks: o.ID, dir: m.dirOfOther(o)}
	if at.dir == "" {
		return at, true
	}
	if at.dir == m.homeDir(sp) {
		return own(nil), true
	}
	if i := slices.IndexFunc(sp.Groups, func(g *state.Group) bool { return g.Path == at.dir }); i >= 0 {
		return own(sp.Groups[i]), true
	}
	return at, true
}

// homeDir is the folder of a space.
func (m *Model) homeDir(sp *state.Space) string {
	t := sp.HomeTab()
	if pane := t.Terminal(); pane != "" {
		return m.client.Pane(pane).Dir
	}
	return t.Dir
}

// docked reports a view of the second sidebar.
func (a *areaTab) docked() bool { return a.tab == "" }

// where is the folder of an area as far as it is known.
func (a *areaTab) where() string { return cmp.Or(a.Dir, a.dir) }

func (a *areaTab) followFolder(at viewFolder, kind state.Kind) {
	a.Content, a.tab, a.from = at.content(kind), "", ""
	a.space, a.group, a.asks, a.dir = at.space, at.group, at.asks, at.dir
}

// areaView is the view of a kind for the folder of the active tab, which it makes for a new one. It is nil without a tab
// and for the prompt, which has no folder.
func (m *Model) areaView(kind state.Kind) *areaTab {
	at, ok := m.viewFolder()
	if !ok || m.areas.make == nil || kind == kindPrompt {
		return nil
	}
	shows := at.content(kind)
	for _, a := range m.areas.tabs {
		if a.docked() && a.Content == shows && a.space == at.space && a.group == at.group {
			if a.asks != at.asks {
				a.asks, a.told = at.asks, false // so that AreaShown comes again
			}
			a.dir = cmp.Or(at.dir, a.dir)
			return a
		}
	}
	// Work that is left goes on in a view of the same folder.
	if i := slices.IndexFunc(m.areas.left, func(a *areaTab) bool { return a.Kind == kind && at.dir != "" && a.where() == at.dir }); i >= 0 {
		return m.adoptView(m.areas.left[i], at)
	}
	m.dropViews()
	made := m.areas.make(m.client.Client, &state.Tab{Kind: kind, Dir: shows.Dir, Away: shows.Away})
	if made == nil {
		return nil
	}
	a := &areaTab{Area: made}
	a.followFolder(at, kind)
	m.addArea(a)
	return a
}

// adoptView has an area that is left go on in the second sidebar, for another folder too.
func (m *Model) adoptView(a *areaTab, at viewFolder) *areaTab {
	m.dropLeft(a)
	a.followFolder(at, a.Kind)
	a.told, a.asked, a.forgone = false, false, false
	m.areas.tabs = append(m.areas.tabs, a)
	return a
}

// dropViews ends the views of other folders than that of a space or worktree that no tab is about any more and that hold
// no work. The shell of a mirror may go through many.
func (m *Model) dropViews() {
	m.areas.tabs = slices.DeleteFunc(m.areas.tabs, func(a *areaTab) bool {
		sp := m.spaceByID(a.space)
		gone := a.docked() && a.Away && !a.told && a.unsaved() == WorkNone && sp != nil && m.tabForDir(sp, a.Dir) == nil
		if gone {
			m.endArea(a)
		}
		return gone
	})
}

// followViews ends the views whose space or worktree group has gone.
func (m *Model) followViews() {
	for _, a := range slices.Clone(m.areas.tabs) {
		if !a.docked() {
			continue
		}
		if _, g := m.groupByID(a.group); m.spaceByID(a.space) == nil || a.group != "" && g == nil {
			m.leaveArea(a)
		}
	}
}

// viewWithKeys is the view that has the keyboard, "" for none.
func (m *Model) viewWithKeys() state.Kind {
	k := m.dock.keys
	if _, tab := m.client.Tab(); k == "" || m.full || tab == nil || tab.ID != m.dock.over && !m.dock.follows {
		return ""
	}
	if !m.narrow() && (m.side.Dock.Folded || !m.side.Dock.front(k)) {
		return ""
	}
	if k == kindPrompt && (m.herePrompt() == nil || !m.promptRoom()) {
		return ""
	}
	return k
}

// viewShows reports that the view is on the screen.
func (m *Model) viewShows(kind state.Kind) bool {
	return slices.ContainsFunc(m.layout().dock, func(b dockBox) bool { return b.Front == kind })
}

// checkViews drops what is left of a keyboard that went elsewhere. A view that shows in the narrow view stays in sight
// once there is more room.
func (m *Model) checkViews() {
	_, tab := m.client.Tab()
	m.followLarge()
	if m.dock.keys == "" || tab == nil {
		return
	}
	if !m.narrow() && !m.full && tab.ID == m.dock.over &&
		(m.side.Dock.Folded || !m.side.Dock.holds(m.dock.keys)) {
		m.side.Dock.open(m.dock.keys, "")
		m.side.save()
	}
	if m.viewWithKeys() == "" {
		m.dock = dockState{}
	}
}

// openView shows a view in front, with the keyboard. ask, unless nil, says what to show there first.
func (m *Model) openView(kind state.Kind, ask func(Area)) {
	_, tab := m.client.Tab()
	if tab == nil || m.away() {
		return
	}
	m.closeFiles()
	if kind == kindPrompt && !m.promptRoom() { // a line in the terminal stands for it
		m.leaveView()
		return
	}
	m.leaveMode()
	m.full = false
	large, beside := m.dock.large, m.dock.beside
	if !m.large() {
		large, beside = m.opensLarge(kind), len(m.side.Dock.Columns) > 0
	}
	switch {
	case kind == kindPrompt:
		large = false // the editor has a layout of its own for that
		m.dockPrompt()
	case !m.narrow():
		m.side.Dock.open(kind, m.dock.keys)
		m.side.save()
	}
	m.dock = dockState{keys: kind, over: tab.ID, large: large, beside: beside}
	if a := m.areaView(kind); a != nil && ask != nil {
		ask(a.Area)
		a.told = false // so that AreaShown comes again
	}
	m.relayout()
}

// closeView takes a view out of the second sidebar. What it holds stays for the next time.
func (m *Model) closeView(kind state.Kind) {
	if kind == kindPrompt {
		m.closePromptView()
		return
	}
	if a := m.areaView(kind); a != nil && a.unsaved() != WorkNone {
		m.hintSay("Unsaved changes in " + a.name() + " are kept, open it to go on")
	}
	if m.narrow() {
		m.toTerminal()
		return
	}
	had, next := m.viewWithKeys() == kind, m.viewAfter(kind)
	if sp := m.space(); sp != nil && m.fitsBoth() {
		m.side.Dock.setLarge(m.foldID(sp.ID), kind, m.large())
	}
	m.side.Dock.close(kind)
	if had {
		m.dock.keys = next
	}
	switch {
	case m.dock.keys == "":
		m.dock = dockState{}
	case had: // in full width it may be of another group
		m.side.Dock.open(next, "")
	}
	m.side.save()
	m.relayout()
}

// viewAfter is the view that shows in the place of one that closes, "" for none.
func (m *Model) viewAfter(kind state.Kind) state.Kind {
	for _, b := range m.layout().dock {
		if i := slices.Index(b.Views, kind); i >= 0 && len(b.Views) > 1 {
			rest := slices.Delete(slices.Clone(b.Views), i, i+1)
			return rest[min(i, len(rest)-1)]
		}
	}
	return ""
}

// leaveView gives the keyboard from the second sidebar to the active tab.
func (m *Model) leaveView() {
	if m.dock.keys != "" {
		m.dock = dockState{}
		m.relayout()
	}
}

// enterDock gives the keyboard to the second sidebar if it stands beside the groups in that direction.
func (m *Model) enterDock(d state.Direction) {
	if l := m.layout(); l.dockAt.Width > 0 && d == dockDirections[m.side.Dock.Side] {
		if b := nextBox(m.keyBoxes(l), l.here(), d, m.side.Dock.last); b != nil {
			m.openArea(b.Front)
		}
	}
}

// keyBoxes are the groups whose view in front takes the keyboard: that of the prompt only with a window.
func (m *Model) keyBoxes(l layout) []dockBox {
	return slices.DeleteFunc(l.dock, func(b dockBox) bool { return b.Front == kindPrompt && m.herePrompt() == nil })
}

// focusFromView goes from the view with the keyboard to the next one in a direction, or back to the active tab where
// that lies there.
func (m *Model) focusFromView(d state.Direction) {
	boxes := m.keyBoxes(m.layout())
	i := slices.IndexFunc(boxes, func(b dockBox) bool { return b.Front == m.dock.keys })
	if i < 0 {
		return
	}
	if b := nextBox(boxes, boxes[i].whole(), d, m.side.Dock.last); b != nil {
		m.openArea(b.Front)
		return
	}
	if sp, _ := m.client.Tab(); sp != nil && opposite[d] == dockDirections[m.side.Dock.Side] {
		m.leaveView()
	}
}

var opposite = map[state.Direction]state.Direction{
	state.Left: state.Right, state.Right: state.Left, state.Up: state.Down, state.Down: state.Up,
}

// parkViews keeps the views of the machine that showed as before while another one does, and brings back those of the
// one that shows now.
func (m *Model) parkViews(before machines.Machine) (parked map[home]parkedViews, back []*areaTab) {
	parked = m.areas.parked
	if parked == nil {
		parked = map[home]parkedViews{}
	}
	at := homeOf(before)
	if slices.ContainsFunc(m.machines(), func(one machines.Machine) bool { return homeOf(one) == at }) {
		views := slices.DeleteFunc(slices.Clone(m.areas.tabs), func(a *areaTab) bool { return !a.docked() })
		parked[at] = parkedViews{orNone(before.Client), views}
	} else {
		for _, a := range m.areas.tabs {
			if a.docked() {
				m.endArea(a)
			}
		}
	}
	now := parked[homeOf(m.machine.now)]
	delete(parked, homeOf(m.machine.now))
	if now.client != nil && now.client != m.client.Client {
		now.client.GiveUp() // it answers what the views still wait for
		reconnect(now.views, m.client.Client)
	}
	return parked, now.views
}

func reconnect(areas []*areaTab, c *client.Client) {
	for _, a := range areas {
		if r, ok := a.Area.(Reconnector); ok {
			r.Reconnect(c)
		}
	}
}

// followParked drops the views of machines that are gone and says so if there was unsaved work.
func (m *Model) followParked() {
	for at, p := range m.areas.parked {
		if slices.ContainsFunc(m.machines(), func(one machines.Machine) bool { return homeOf(one) == at }) {
			continue
		}
		delete(m.areas.parked, at)
		for _, a := range p.views {
			m.endArea(a)
		}
		if worstWork(p.views) > WorkStored {
			m.informOver(m.pop, "A machine is gone", "Unsaved changes there are lost.")
		}
	}
}

// parkedWork is the worst work in the views of machines that do not show, of one of them unless id is "".
func (m *Model) parkedWork(id string) (worst Work) {
	for at, p := range m.areas.parked {
		if id == "" || at.id == id {
			worst = max(worst, worstWork(p.views))
		}
	}
	return worst
}

func worstWork(areas []*areaTab) (worst Work) {
	for _, a := range areas {
		worst = max(worst, a.unsaved())
	}
	return worst
}
