package ui

import (
	"math"
	"strconv"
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
	onBorder                   // between panes
	onButton
	onRetry
	onTab // of the tab row, up to onFull
	onClose
	onRename
	onNewTab
	onPrev
	onNext
	onArea
	onBeside
	onSplitButton
	onEditPrompt
	onFull
	onDivider
	onAreaBody
	onUnfull // the way out of full screen
	onNotice
	onToast
	onEdge // of the sidebar, up to onAgentBar
	onSideToggle
	onNewSpace
	onSplit // between spaces and agents
	onSort
	onSpacesTab
	onAgentsTab
	onSpaces // the list
	onHost   // the heading of a machine
	onHostFold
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
	onPrompt  // the window of a prompt and all around it
	onMode    // the badge of copy or resize mode
	onFloat   // the screen of a popup
	onFloatClose
	onFloatAway // the frame of a popup and all around it
	onSwitch    // the foot of the narrow view, up to onModeKey
	onBack
	onModeKey
	onSwitchItem // a line of the switcher
	onKeyBar     // the bar after the prefix
	onKeyBarAway // around it
	onStatus     // a part of the status line
)

// fullWidth is the width of the button that leaves full screen.
const fullWidth = 3

// target is what a surface of the router stands for.
type target struct {
	kind   targetKind
	tile   tile
	border state.Border
	action string
	id     state.ID // of a tab, space, group or pane
	// machine is the one of a row or heading in the sidebar.
	machine string
	row     int // of the picker
	area    int
}

// drag is what the held button moves. grab is where in the border or thumb it
// was taken.
type drag struct {
	grab    int
	x, y    int            // where the mouse of a program last was on its pane
	ratio   *api.PaneRatio // not sent yet
	last    api.PaneRatio
	sentAt  time.Time
	ticking bool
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
	case m.prompt != nil:
		m.placePromptWindow(l, add)
	case m.picker != nil:
		m.placePicker(add)
		m.placeBars(add)
	default:
		m.placeAll(l, add)
		m.placeKeyBar(add)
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
	if !m.covered() {
		m.placePanes(l.panes, add)
	}
	for _, it := range m.bar(l.row.Width) {
		add(Surface{ID: it.id, Rect: Rect{l.row.X + it.x, l.row.Y, it.w, 1}}, it.target)
	}
	if m.shownArea() != nil {
		add(Surface{ID: "divider", Rect: l.divider}, target{kind: onDivider})
		add(Surface{ID: "areabody", Rect: l.area}, target{kind: onAreaBody})
	}
	if r, _ := m.noticeBox(l.panes); r.Height > 0 {
		add(Surface{ID: "notice", Rect: r}, target{kind: onNotice})
	}
	if r, _ := m.toastBox(l.panes); r.Height > 0 {
		add(Surface{ID: "toast", Rect: r}, target{kind: onToast})
	}
	m.placeFoot(l, add) // over what reaches below the terminal
	if m.full {         // on the left, where no frame has a button
		add(Surface{ID: "unfull", Rect: Rect{0, 0, fullWidth, 1}}, target{kind: onUnfull})
	}
	if r, _ := m.modeBox(l.panes); r.Height > 0 {
		add(Surface{ID: "mode", Rect: r}, target{kind: onMode})
		if m.mode.kind == navigateOn && r.Width > closeCells { // before its ×, the list to click
			list := Rect{r.X, r.Y, r.Width - closeCells, 1}
			add(Surface{ID: "modelist", Rect: list}, target{kind: onMode, action: actSpaceList})
		}
	}
	if l.side.Width > 0 {
		m.placeSide(l.side, add)
	}
	m.placeStatus(l.status, add)
}

func (m *Model) placePanes(area Rect, add func(Surface, target)) {
	tiles := m.tiles(area)
	for _, t := range tiles {
		if t.sides != 0 {
			add(Surface{ID: "frame:" + string(t.id), Rect: t.outer}, target{kind: onFrame, tile: t})
		}
	}
	if _, tab := m.client.Tab(); tab != nil {
		for i, b := range tab.Borders() {
			if r, ok := borderRect(area, b, m.client.Framing()); ok {
				add(Surface{ID: "border:" + strconv.Itoa(i), Rect: r}, target{kind: onBorder, border: b})
			}
		}
	}
	for _, t := range tiles {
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
			add(s, target{kind: onButton, action: frameButtons[i].action})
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
	m.client.Ordered(func() {
		if m.syncing {
			m.placeSurfaces()
		}
		m.hoverMouse(ev)
		if m.link != nil && (ev.Button == Left || ev.Kind == Release) {
			m.link.events = append(m.link.events, ev)
			return
		}
		if ev.Kind == Press && ev.Button == Left {
			m.clearSelection()
		}
		if !m.askLink(ev) {
			m.route(ev)
		}
	})
}

func (m *Model) route(ev Event) {
	if m.full && ev.Kind == Motion && ev.Button == None && m.peek != (ev.Y == 0) {
		m.peek, m.dirty = ev.Y == 0, true
	}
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

// focusAt gives the keyboard to the pane or area under the pointer. A press
// elsewhere also ends the editing of a name and hides the way out of full
// screen.
func (m *Model) focusAt(ev Event) {
	s, _ := m.router.at(ev.X, ev.Y)
	t, ok := m.targets[s.ID]
	if ev.Kind == Press {
		if m.mode.kind == navigateOn && t.kind != onMode && t.kind != onModeKey {
			m.leaveMode() // a click elsewhere goes where it is made
		}
		if t.kind != onRename {
			m.commitRename()
		}
		if m.peek && t.kind != onUnfull {
			m.peek, m.dirty = false, true
		}
	}
	switch {
	case !ok:
	case t.kind == onAreaBody && ev.Kind == Press:
		m.areas.focused, m.dirty = true, true
	case t.kind == onFrame || t.kind == onScreen || t.kind == onBar:
		if m.areas.focused {
			m.areas.focused, m.dirty = false, true
		}
		m.focusPane(t.tile.id)
	}
}

func (m *Model) gesture(g Gesture) {
	t, ok := m.targets[g.Surface]
	if !ok {
		if g.Kind == DragCancel { // what was dragged is gone
			m.side.dragged, m.side.slot, m.tabDrop, m.dirty = "", nil, nil, true
			m.dropDrag() // its pane is out of view
		}
		return
	}
	if m.contextGesture(t, g) {
		return
	}
	switch t.kind {
	case onTab:
		m.tabGesture(t.id, g)
	case onClose, onNewTab, onPrev, onNext, onArea, onBeside, onSplitButton, onEditPrompt, onFull:
		m.barGesture(t, g)
	case onDivider:
		m.dragDivider(g)
	case onAreaBody:
		m.toArea(g)
	case onUnfull, onNotice, onToast, onButton, onRetry, onMode, onStatus:
		if clicked(g) {
			m.pushed(t)
		}
	case onBorder:
		m.dragBorder(t.border, g)
	case onBar, onScreen:
		m.paneGesture(t, g)
	case onPick, onPicker, onAway, onMenu, onItem, onPopup, onOutside, onSwitchItem, onSwitch, onBack, onModeKey,
		onKeyBar, onKeyBarAway:
		m.overlayGesture(t, g)
	case onPrompt:
		m.promptGesture(g)
	case onFloat, onFloatClose, onFloatAway:
		m.floatGesture(t, g)
	default:
		m.sideGesture(t, g)
	}
}

// pushed does what a button on top of the panes is for.
func (m *Model) pushed(t target) {
	switch t.kind {
	case onUnfull:
		m.leaveFull()
	case onNotice:
		m.closeNotice()
	case onToast:
		m.openToast()
	case onMode:
		if t.action == actSpaceList {
			m.client.Ordered(m.pickSpace)
		} else {
			m.leaveMode()
		}
	case onStatus:
		m.client.Ordered(func() { m.statusClick(t.action) })
	case onRetry:
		m.client.Act(api.MethodPaneFocus, api.Target{ID: t.id})
		m.client.Send(api.MethodPaneRetry, api.Target{ID: t.id})
	default:
		m.do(t.action)
	}
}

// clicked reports a click of the left button.
func clicked(g Gesture) bool { return (g.Kind == Click || g.Kind == DoubleClick) && g.Button == Left }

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

// leaveFull needs a first tap to show the button where the terminal reports no
// motion.
func (m *Model) leaveFull() {
	if !m.peek {
		m.peek, m.dirty = true, true
		return
	}
	m.toggleFull()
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

func (m *Model) dragBorder(b state.Border, g Gesture) {
	area := within(m.layout().panes, b.Area)
	at, start, from, room, side := g.X, g.StartX, area.X, area.Width, api.Right
	if b.Side == state.Down {
		at, start, from, room, side = g.Y, g.StartY, area.Y, area.Height, api.Down
	}
	switch g.Kind {
	case DragStart:
		m.drag.grab = start - (from + b.Pos - origin(b))
		m.drag.last = api.PaneRatio{}
	case DragMove, DragEnd:
	default:
		return
	}
	ratio := float64(at-m.drag.grab-from) / float64(max(room, 1))
	next := api.PaneRatio{Pane: b.Pane, Side: side, Ratio: math.Min(state.MaxRatio, math.Max(state.MinRatio, ratio))}
	if next != m.drag.last {
		m.drag.last, m.drag.ratio = next, &next
	}
	if g.Kind == DragEnd || m.now().Sub(m.drag.sentAt) >= ratioInterval {
		m.sendRatio()
	}
}

// origin is where the split of a border starts, on its own axis.
func origin(b state.Border) int {
	if b.Side == state.Down {
		return b.Area.Y
	}
	return b.Area.X
}

func (m *Model) sendRatio() {
	if r := m.drag.ratio; r != nil {
		m.drag.ratio, m.drag.sentAt = nil, m.now()
		m.client.SendLatest("ratio", api.MethodPaneRatio, *r)
	}
}
