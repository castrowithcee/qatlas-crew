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
)

// target is what a surface of the router stands for.
type target struct {
	kind   targetKind
	tile   tile
	border state.Border
	action string
}

// drag is what the held button moves. grab is where in the border or thumb it
// was taken.
type drag struct {
	grab    int
	ratio   *api.PaneRatio // not sent yet
	last    api.PaneRatio
	sentAt  time.Time
	ticking bool
}

// placeSurfaces tells the router what is where now.
func (m *Model) placeSurfaces() {
	area := paneArea(m.width, m.height)
	m.targets = map[string]target{}
	var out []Surface
	add := func(s Surface, t target) {
		m.targets[s.ID] = t
		out = append(out, s)
	}
	tiles := m.tiles(area)
	for _, t := range tiles {
		if t.framed {
			add(Surface{ID: "frame:" + string(t.id), Rect: t.outer}, target{kind: onFrame, tile: t})
		}
	}
	if _, tab := m.client.Tab(); tab != nil {
		for i, b := range tab.Borders() {
			add(Surface{ID: "border:" + strconv.Itoa(i), Rect: borderRect(area, b)}, target{kind: onBorder, border: b})
		}
	}
	for _, t := range tiles {
		wants := t.screen != nil && t.screen.Mouse != proto.MouseOff
		add(Surface{ID: "pane:" + string(t.id), Rect: t.inner, Passthrough: wants}, target{kind: onScreen, tile: t})
		if t.bar.Width > 0 {
			add(Surface{ID: "bar:" + string(t.id), Rect: t.bar}, target{kind: onBar, tile: t})
		}
		for i, s := range t.buttons() {
			add(s, target{kind: onButton, action: frameButtons[i].action})
		}
	}
	for _, g := range m.router.SetSurfaces(out) {
		m.gesture(g)
	}
}

// borderRect covers the two frame lines that meet at a border.
func borderRect(area Rect, b state.Border) Rect {
	r := within(area, b.Area)
	if b.Side == state.Right {
		return Rect{area.X + b.Pos - 1, r.Y, 2, r.Height}
	}
	return Rect{r.X, area.Y + b.Pos - 1, r.Width, 2}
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
	m.client.Ordered(func() {
		if m.syncing {
			m.placeSurfaces()
		}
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
	if ev.Kind == Wheel || ev.Kind == Press && ev.Button == Left {
		m.focusAt(ev.X, ev.Y)
	}
	for _, g := range m.router.Handle(ev) {
		m.gesture(g)
	}
}

// focusAt focuses the pane under the pointer, if there is one.
func (m *Model) focusAt(x, y int) {
	s, ok := m.router.at(x, y)
	if t := m.targets[s.ID]; ok && t.kind != onBorder && t.kind != onButton {
		m.focusPane(t.tile.id)
	}
}

func (m *Model) gesture(g Gesture) {
	t, ok := m.targets[g.Surface]
	if !ok {
		return
	}
	switch t.kind {
	case onButton:
		if (g.Kind == Click || g.Kind == DoubleClick) && g.Button == Left {
			m.do(t.action)
		}
	case onBorder:
		m.dragBorder(t.border, g)
	case onBar, onScreen:
		switch {
		case g.Kind == Forward:
			m.sendMouse(t.tile, g.Event, g.LX, g.LY)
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
	out := api.PaneMouse{
		Pane: t.id, Mods: ev.Mods, Button: api.MouseButton(ev.Button), // same numbers, a test pins them
		Col: min(max(x, 0), int(t.screen.Cols)-1), Row: min(max(y, 0), int(t.screen.Rows)-1),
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

// dragBar scrolls to where the pointer takes the thumb. A click beside the
// thumb brings its middle there.
func (m *Model) dragBar(t tile, g Gesture) {
	if g.Button != Left || t.screen == nil {
		return
	}
	bar := newScrollbar(t.screen, t.bar.Height)
	start := g.StartY - t.bar.Y
	switch g.Kind {
	case Click, DoubleClick:
		if bar.onThumb(g.LY) {
			return
		}
		m.drag.grab = bar.length / 2
	case DragStart:
		m.drag.grab = bar.length / 2
		if bar.onThumb(start) {
			m.drag.grab = start - bar.top
		}
	case DragMove, DragEnd:
	default:
		return
	}
	m.client.SendLatest("scroll", api.MethodPaneScrollTo,
		api.PaneScrollTo{Pane: t.id, Offset: bar.offsetAt(g.LY - m.drag.grab)})
}

func (m *Model) dragBorder(b state.Border, g Gesture) {
	area := within(paneArea(m.width, m.height), b.Area)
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

// cursor is that of the focused program.
func (m *Model) cursor(tiles []tile) *tea.Cursor {
	for _, t := range tiles {
		if !t.focused || t.screen == nil || !t.screen.Cursor.Visible {
			continue
		}
		at := t.screen.Cursor
		x, y := int(at.X), int(at.Y)
		if x >= t.inner.Width || y >= t.inner.Height || t.inner.X+x >= m.width || t.inner.Y+y >= m.height {
			continue
		}
		c := tea.NewCursor(t.inner.X+x, t.inner.Y+y)
		c.Shape, c.Blink = cursorShapes[at.Shape], at.Blinking
		return c
	}
	return nil
}

var cursorShapes = map[proto.CursorShape]tea.CursorShape{
	proto.CursorBlock: tea.CursorBlock, proto.CursorHollow: tea.CursorBlock,
	proto.CursorBar: tea.CursorBar, proto.CursorUnderline: tea.CursorUnderline,
}
