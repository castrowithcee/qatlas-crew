package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// ratioInterval is the shortest time between two moves of a border.
const ratioInterval = 33 * time.Millisecond

// ratioMsg says that a held back move of a border may go out.
type ratioMsg struct{}

func (ratioMsg) fire(m *Model) {
	m.drag.ticking = false
	m.sendRatio()
}

type targetKind int

const (
	onFrame  targetKind = iota // of a pane, the focus is all it takes
	onScreen                   // of a pane
	onBar                      // the scrollbar of a pane
	onBorder                   // between groups
	onButton
	onRetry
	onRow // of the tabs of a group, where nothing is
	onTab // of that row, up to onFull
	onClose
	onRename
	onNewTab
	onPrev
	onNext
	onArea
	onSplitButton
	onEditPrompt
	onFull
	onFiles // opens and closes the Files window, up to onFilesLine
	onFilesTab
	onFilesClose
	onFilesNew
	onFilesPlaces // lists the places in the narrow view
	onFilesStep   // to the tab beside the shown one
	onFilesPanes  // a button for the panes, with action its id
	onFilesPane   // a pane whose machine is away
	onFilesLine   // between two panes
	onPlace       // a line of the sidebar of the Files window, with action its id, up to onPlacesBar
	onPlaces
	onPlacesBar
	onAreaBody // of a tab, or with action of a view
	onView     // a tab of the second sidebar
	onViewClose
	onViewSize
	onViewOptions
	onDockEdge // between the groups and the second sidebar
	onDockCut  // between the views in that
	onDockFold // the button that collapses it
	onUnfull   // the way out of full screen
	onNotice
	onToast
	onUndo
	onEdge // of the sidebar, up to onAgentBar
	onSideToggle
	onNewSpace
	onSplit // between spaces and agents
	onSort
	onSpacesTab
	onAgentsTab
	onListHead // of stacked lists
	onSpaces   // the list
	onHost     // the heading of a machine
	onPinned   // the heading of the pinned spaces
	onSpace
	onGroups // folds the groups of a space
	onSpaceBar
	onAgents
	onAgent
	onAgentBar
	onPick // a row of the folder picker
	onPicker
	onAway    // around it
	onMenu    // opens the global menu
	onItem    // a line of a menu or a button of a dialog
	onPopup   // the rest of it
	onOutside // around it
	onPrompt  // the window of a prompt
	onMode    // the badge of copy or resize mode
	onFloat   // the screen of a popup
	onFloatClose
	onFloatAway // the frame of a popup and all around it
	onSwitch    // the foot of the narrow view, up to onModeKey
	onBack
	onModeKey
	onSwitchItem // a line of the switcher
	onStatus     // a part of the status line
	onTour       // the tour and, with action "", what it keeps the mouse off
)

// target is what a surface of the router stands for.
type target struct {
	kind   targetKind
	tile   tile
	border state.Border
	cut    dockCut
	room   Rect     // what the split of the border divides
	stack  state.ID // the group whose row this is part of, "" for the toolbar
	action string
	id     state.ID // of a tab, space, group or pane
	// machine is the one of a row or heading in the sidebar.
	machine string
	row     int // of the picker
	prompt  *promptWindow
	tip     string   // of the tooltip, where the kind alone does not tell it
	name    string   // of its button for the tooltip, where the kind alone does not tell it
	tipKey  string   // the key it names
	area    *areaTab // of the Files window
	pane    int      // of that window
}

// drag is what the held button moves. grab is where in the border or thumb it
// was taken.
type drag struct {
	grab    int
	x, y    int          // where the mouse of a program last was on its pane
	ratio   *borderRatio // not sent yet
	last    borderRatio
	sentAt  time.Time
	ticking bool
	prompt  promptDrag
}

// placeSurfaces tells the router what is where now.
func (m *Model) placeSurfaces() {
	l := m.layout()
	m.targets = map[string]target{}
	var out []Surface
	add := func(s Surface, t target) {
		m.targets[s.ID] = t
		out = append(out, s)
	}
	switch {
	case m.pop != nil:
		m.pop.place(m, add)
		m.placeBars(add)
	case m.float != nil:
		m.placeFloat(add)
	case m.picker != nil:
		m.placePicker(add)
		m.placeBars(add)
	case m.tour.on:
		m.placeTour(add)
	default:
		m.placeAll(l, add)
	}
	for _, g := range m.router.SetSurfaces(out) {
		m.gesture(g)
	}
}

func (m *Model) placeAll(l layout, add func(Surface, target)) {
	add = m.placeAway(add)
	if !m.mouseSettings().Capture {
		add = withoutControls(add)
	}
	m.placeParts(l, add)
}

// placeParts places the parts of the screen, whatever works with the mouse.
func (m *Model) placeParts(l layout, add func(Surface, target)) {
	m.placePanes(l, add)
	m.placeAreas(l, add)
	m.placeFiles(l, add)
	m.placeRows(l, add)
	m.placePrompts(add) // over the rows of the groups below
	if r, _ := m.noticeBox(l.panes); r.Height > 0 {
		add(Surface{ID: "notice", Rect: r}, target{kind: onNotice})
	}
	if r, _ := m.toastBox(l.panes); r.Height > 0 {
		tip := ""
		if t, _ := m.alerts.toasts.Shown(); t.Leftovers {
			tip = "Show the leftover processes"
		}
		add(Surface{ID: "toast", Rect: r}, target{kind: onToast, tip: tip})
	}
	m.placeUndo(l.panes, add)
	m.placeFoot(l, add) // over what reaches below the terminal
	m.placeMode(l, add)
	m.placeMenuBar(l.menu, add)
	if l.side.Width > 0 && m.inFiles() {
		m.placeFilesSide(l.side, add)
	} else if l.side.Width > 0 {
		m.placeSide(l.side, add)
	}
	m.placeStatus(l.status, add)
}

func (m *Model) placePanes(l layout, add func(Surface, target)) {
	tiles := m.tiles(l)
	for _, t := range tiles {
		if t.framed {
			add(Surface{ID: "frame:" + string(t.id), Rect: t.outer}, target{kind: onFrame, tile: t})
		}
	}
	for _, t := range tiles {
		m.watchPaths(t)
		wants := t.screen != nil && t.screen.Mouse != proto.MouseOff
		add(Surface{ID: "pane:" + string(t.id), Rect: t.inner, Passthrough: wants, PassRight: m.client.Pane(t.id).PassRight,
			PassMods: m.passModifiers()}, target{kind: onScreen, tile: t})
		if r := m.retryButton(t, m.client.Pane(t.id)); r.Width > 0 {
			add(Surface{ID: "retry:" + string(t.id), Rect: r}, target{kind: onRetry, id: t.id})
		}
		if t.bar.Width > 0 {
			add(Surface{ID: "bar:" + string(t.id), Rect: t.bar}, target{kind: onBar, tile: t})
		}
		if !m.mouseSettings().Capture {
			continue
		}
		for i, s := range t.buttons() {
			add(s, target{kind: onButton, action: t.frameButtons()[i].action})
		}
	}
}

var buttons = map[tea.MouseButton]Button{tea.MouseLeft: Left, tea.MouseMiddle: Middle, tea.MouseRight: Right}

var wheels = map[tea.MouseButton]Event{
	tea.MouseWheelUp: {Kind: Wheel, Steps: -1}, tea.MouseWheelDown: {Kind: Wheel, Steps: 1},
	tea.MouseWheelLeft:  {Kind: Wheel, Steps: -1, Sideways: true},
	tea.MouseWheelRight: {Kind: Wheel, Steps: 1, Sideways: true},
}

// routerEvent reads a mouse message. ok is false for buttons nobody uses.
func routerEvent(msg tea.MouseMsg) (ev Event, ok bool) {
	in := msg.Mouse()
	b, known := buttons[in.Button]
	switch msg.(type) {
	case tea.MouseClickMsg:
		ev, ok = Event{Kind: Press, Button: b}, known
	case tea.MouseReleaseMsg:
		// Old terminals do not say which button it was.
		ev, ok = Event{Kind: Release, Button: b}, known || in.Button == tea.MouseNone
	case tea.MouseMotionMsg:
		ev, ok = Event{Kind: Motion, Button: b}, known || in.Button == tea.MouseNone
	case tea.MouseWheelMsg:
		ev, ok = wheels[in.Button]
	}
	ev.X, ev.Y, ev.Mods = in.X, in.Y, wireMods(in.Mod)
	return ev, ok
}

func (m *Model) mouse(msg tea.MouseMsg) {
	ev, ok := routerEvent(msg)
	if !ok {
		return
	}
	m.toCells(&ev)
	m.ordered(func() {
		if m.syncing {
			m.placeSurfaces()
		}
		m.hoverMouse(ev)
		if m.link != nil && (ev.Button == Left || ev.Kind == Release) {
			m.link.events = append(m.link.events, ev)
			return
		}
		if ev.Kind == Press && ev.Button == Left {
			m.pressMark(ev)
			m.clearTexts()
		}
		if !m.askLink(ev) && !m.dragWheel(ev) {
			m.route(ev)
		}
		if ev.Kind == Release {
			m.releaseMark()
		}
		m.followPointer(ev)
		m.followTip(ev)
	})
}

func (m *Model) route(ev Event) {
	if ev.Kind == Wheel || ev.Kind == Press && (ev.Button == Left || ev.Button == Right && m.router.passes(ev)) {
		m.focusAt(ev)
	}
	for _, g := range m.router.Handle(ev) {
		m.gesture(g)
	}
	if ev.Kind == Press && ev.Button == Left {
		if s, ok := m.router.at(ev.X, ev.Y); ok && m.waitsLong(s, ev) {
			m.later = append(m.later, m.after(LongPressDelay, func(time.Time) tea.Msg { return longMsg{} }))
		}
	}
}

// pressed has a press on t end navigate mode and the editing of a name, unless it
// is for them.
func (m *Model) pressed(t target) {
	if m.mode.kind == navigateOn && t.kind != onMode && t.kind != onModeKey {
		m.leaveMode() // a click elsewhere goes where it is made
	}
	if t.kind != onRename {
		m.commitRename()
	}
}

// focusAt gives the keyboard to the pane, group, prompt or area under the pointer.
func (m *Model) focusAt(ev Event) {
	s, _ := m.router.at(ev.X, ev.Y)
	t, ok := m.targets[s.ID]
	if ev.Kind == Press {
		m.pressed(t)
	}
	switch {
	case !ok:
	case t.area != nil || t.kind == onFilesPane:
		if ev.Kind == Press {
			m.focusFilesPane(t.pane)
		}
	default:
		m.focusTarget(t, ev)
	}
}

func (m *Model) focusTarget(t target, ev Event) {
	switch {
	case t.kind == onAreaBody && ev.Kind == Press && t.action != "":
		m.openArea(state.Kind(t.action))
	case t.kind == onAreaBody && ev.Kind == Press:
		m.selectTab(t.id)
	case t.kind == onFrame || t.kind == onScreen || t.kind == onBar:
		m.focusPane(t.tile.id)
		if w := t.tile.prompt; w != nil && ev.Kind == Press && t.kind != onBar { // scrolling is no reason to stop writing
			m.giveKeys(w)
		}
	case t.kind == onPrompt:
		m.focusPrompt(t.prompt, ev.Kind == Press)
	case t.stack != "" && ev.Kind == Press:
		m.focusStack(t.stack)
	}
}

func (m *Model) gesture(g Gesture) {
	if !m.draggedFiles(g) {
		m.gestureOnTarget(g)
	}
}

func (m *Model) gestureOnTarget(g Gesture) {
	t, ok := m.targets[g.Surface]
	if !ok {
		m.gestureOnNothing(g)
		return
	}
	if m.contextGesture(t, g) || m.filesGesture(t, g) {
		return
	}
	switch t.kind {
	case onTab:
		m.tabGesture(t, g)
	case onRename, onClose, onNewTab, onPrev, onNext, onArea, onSplitButton, onEditPrompt, onFull:
		m.barGesture(t, g)
	case onAreaBody:
		m.areaGesture(t, g)
	case onView, onViewClose, onViewSize, onViewOptions, onDockEdge, onDockCut, onDockFold:
		m.dockGesture(t, g)
	case onUnfull, onNotice, onToast, onUndo, onButton, onRetry, onMode, onStatus:
		if clicked(g) {
			m.pushed(t)
		}
	case onBorder:
		m.borderGesture(t, g)
	case onBar, onScreen:
		m.paneGesture(t, g)
	case onPick, onPicker, onAway, onMenu, onItem, onPopup, onOutside, onSwitchItem, onSwitch, onBack, onModeKey, onTour:
		m.overlayGesture(t, g)
	case onPrompt:
		m.promptGesture(t.prompt, g)
	case onFloat, onFloatClose, onFloatAway:
		m.floatGesture(t, g)
	default:
		m.sideGesture(t, g)
	}
}

func (m *Model) gestureOnNothing(g Gesture) {
	if g.Kind == DragCancel { // what was dragged is gone
		m.side.dragged, m.side.slot, m.aim, m.tabDrop, m.dirty = "", nil, nil, nil, true
		m.dropDrag() // its pane is out of view
		m.drag.prompt = promptDrag{}
	}
}

// pushed does what a button on top of the panes is for.
func (m *Model) pushed(t target) {
	switch t.kind {
	case onUnfull:
		m.toggleFull()
	case onNotice:
		m.closeNotice()
	case onToast:
		m.openToast()
	case onUndo:
		m.clickUndo()
	case onMode:
		if t.action == actSpaceList {
			m.client.Ordered(m.pickSpace)
		} else {
			m.leaveMode()
		}
	case onStatus:
		m.client.Ordered(func() { m.statusClick(t.action) })
	case onRetry:
		m.focusPane(t.id)
		m.client.Send(api.MethodPaneRetry, api.Target{ID: t.id})
	default:
		m.do(t.action)
	}
}

func (m *Model) paneGesture(t target, g Gesture) {
	switch {
	case g.Kind == Forward:
		m.forwardMouse(t.tile, g)
	case g.Kind == WheelStep && m.wheelOutput(t.tile, g):
	case g.Kind == WheelStep:
		ev := Event{Kind: Wheel, Steps: g.Steps, Sideways: g.Sideways, Mods: g.Mods}
		m.sendMouse(t.tile, ev, g.LX, g.LY)
		if m.mark.dragging && m.mark.pane == t.tile.id {
			m.extendSelection(t.tile) // the view moved under the pointer
		}
	case t.kind == onBar:
		m.dragBar(t.tile, g)
	default:
		m.selecting(t.tile, g)
	}
}

func wheelButton(ev Event) api.MouseButton {
	switch {
	case ev.Sideways && ev.Steps < 0:
		return api.WheelLeft
	case ev.Sideways:
		return api.WheelRight
	case ev.Steps < 0:
		return api.WheelUp
	}
	return api.WheelDown
}

// sendMouse passes an event on. The server knows whether the program wants it
// or the scrollback moves.
func (m *Model) sendMouse(t tile, ev Event, x, y int) {
	if t.screen == nil {
		return
	}
	y += t.skip
	out := api.PaneMouse{
		Pane: t.id, Mods: ev.Mods, Button: api.MouseButton(ev.Button), // same numbers, a test pins them
		Col: min(max(x, 0), int(t.screen.Cols)-1), Row: min(max(y, 0), int(t.screen.Rows)-1),
		Offset: mouseOffset(t, ev, x, y),
	}
	if ev.Repeat && out.Offset == nil {
		return
	}
	switch ev.Kind {
	case Motion:
		out.Action = api.MouseMotion
		if ev.Button != None || t.screen.Mouse == proto.MouseMotion {
			m.client.SendLatest("mouse", api.MethodPaneMouse, out)
		}
		return
	case Release:
		out.Action = api.MouseRelease
	case Wheel:
		out.Button = wheelButton(ev)
	}
	m.client.Flush("mouse")
	m.client.Send(api.MethodPaneMouse, out)
}

// dragBar scrolls to where the pointer takes the thumb.
func (m *Model) dragBar(t tile, g Gesture) {
	if t.screen == nil {
		return
	}
	if below, ok := newScrollbar(t, t.bar.Height).drag(g, t.bar.Y, &m.drag.grab); ok {
		_, offset := m.goBack(t, below)
		m.client.SendLatest("scroll", api.MethodPaneScrollTo, api.PaneScrollTo{Pane: t.id, Offset: offset})
	}
}
