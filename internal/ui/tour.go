package ui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	tourName  = "Take the tour"
	tourWidth = 48
)

var tourTips = map[string]string{"Skip": "End the tour", "Back": "The stop before", "Next": "The next stop",
	"Done": "End the tour"}

// tourKeys are the keys of its buttons, by their actions.
var tourKeys = map[string]string{"skip": "esc", "back": "left", "next": "enter"}

// tour is the walk over the real places of the screen. It gives way to every question and goes on after it.
type tour struct {
	on   bool
	step int // in tourSteps, of which only those with a place on the screen count
}

// tourStep is one stop: at picks the surfaces that make up its place. All of them count, or only those in the row of
// the first one.
type tourStep struct {
	title, text string
	at          func(id string, t target) bool
	oneRow      bool
}

func oneOf(ids ...string) func(string, target) bool {
	return func(id string, _ target) bool { return slices.Contains(ids, id) }
}

func (m *Model) tourSteps() []tourStep {
	return []tourStep{
		{title: "Everything about Crew", text: "Settings, keys, snippets, sessions and this tour are behind the name.",
			at: oneOf("menu")},
		{title: "Your work", text: "Spaces are your project folders. Agents shows who waits for you.",
			at: oneOf("spacestab", "agentstab", "spaceshead", "agentshead")},
		{title: "Tabs",
			text: "A tab shows one thing: a terminal, a file or a diff. Split puts another group beside it.",
			at:   func(id string, _ target) bool { return strings.HasPrefix(id, "row:") }, oneRow: true},
		{title: "Overview, Files and Git", text: "They show the project of the active tab and open in this sidebar.",
			at:     func(_ string, t target) bool { return t.kind == onArea || t.kind == onView || t.kind == onViewClose },
			oneRow: true},
		{title: "All files", text: "Every folder on every machine, apart from the project.", at: oneOf("files")},
		{title: "Search for anything", text: m.actionsKeys()[0] + " finds every action, setting and space.",
			at: oneOf("actions")},
		{title: "Everything in one place", text: "Tap here for spaces, agents, tabs, files and settings.",
			at: oneOf("switch")},
	}
}

func (m *Model) startTour() {
	m.commitRename()
	m.pop = nil
	m.tour = tour{on: true}
	m.relayout()
}

// followTour keeps the places of the tour on the screen: no full screen and no collapsed sidebar while it runs.
func (m *Model) followTour() {
	if !m.tour.on {
		return
	}
	m.full = false
	if !m.narrow() {
		m.side.Hidden = false // for this run only, the choice of the user stays saved
	}
}

// touring reports that the tour has the screen. Everything that asks something goes first.
func (m *Model) touring() bool { return m.tour.on && m.pop == nil && m.picker == nil && m.float == nil }

// tourStop is a step that has a place now.
type tourStop struct {
	tourStep
	index int // in tourSteps
	hole  Rect
}

// tourStops are the steps that have a place among shown, and which of them is the current one.
func (m *Model) tourStops(shown []Surface) (stops []tourStop, at int) {
	for i, s := range m.tourSteps() {
		hole, found := Rect{}, false
		for _, f := range shown {
			t := m.targets[f.ID]
			if f.Rect.Width <= 0 || f.Rect.Height <= 0 || !s.at(f.ID, t) || s.oneRow && found && f.Rect.Y != hole.Y {
				continue
			}
			if found {
				hole = union(hole, f.Rect)
			} else {
				hole, found = f.Rect, true
			}
		}
		if found {
			stops = append(stops, tourStop{s, i, hole})
		}
	}
	at = slices.IndexFunc(stops, func(s tourStop) bool { return s.index >= m.tour.step })
	if at < 0 {
		at = len(stops) - 1
	}
	return stops, at
}

func union(a, b Rect) Rect {
	x, y := min(a.X, b.X), min(a.Y, b.Y)
	return Rect{x, y, max(a.X+a.Width, b.X+b.Width) - x, max(a.Y+a.Height, b.Y+b.Height) - y}
}

// tourGo goes by steps from the current one, past the last one the tour ends.
func (m *Model) tourGo(by int) {
	stops, at := m.tourStops(m.router.surfaces)
	if to := max(at+by, 0); to < len(stops) {
		m.tour.step = stops[to].index
	} else {
		m.tour = tour{}
	}
	m.relayout()
}

func (m *Model) endTour() {
	m.tour = tour{}
	m.relayout()
}

func (m *Model) tourKey(k tea.Key) bool {
	if !m.touring() {
		return false
	}
	m.swallowed[k.Code] = true
	switch k.Code {
	case tea.KeyEscape:
		m.endTour()
	case tea.KeyEnter, tea.KeyKpEnter, tea.KeyRight, tea.KeyKpRight:
		m.tourGo(1)
	case tea.KeyLeft, tea.KeyKpLeft:
		m.tourGo(-1)
	}
	return true
}

func (m *Model) tourGesture(t target, g Gesture) {
	if !clicked(g) {
		return
	}
	switch t.action {
	case "skip":
		m.endTour()
	case "back":
		m.tourGo(-1)
	case "next":
		m.tourGo(1)
	}
}

// tourWindow is the current stop with the window that explains it.
type tourWindow struct {
	stop        tourStop
	box         Rect
	lines       []string
	count       string
	buttons     []footButton
	found, last bool
}

func (m *Model) tourWindow(shown []Surface) tourWindow {
	stops, at := m.tourStops(shown)
	if at < 0 {
		return tourWindow{}
	}
	w := tourWindow{stop: stops[at], found: true, last: at == len(stops)-1,
		count: strconv.Itoa(at+1) + " of " + strconv.Itoa(len(stops))}
	width := min(tourWidth, m.width)
	w.lines = wrapped(m, w.stop.text, width-4)
	w.box = besides(w.stop.hole, width, min(len(w.lines)+5, m.height), m.width, m.height)
	labels := [][2]string{{"skip", "Skip"}, {"back", "Back"}, {"next", "Next"}}
	if w.last {
		labels[2][1] = "Done"
	}
	if at == 0 {
		labels = slices.Delete(labels, 1, 2)
	}
	x, y := w.box.X+w.box.Width-2, w.box.Y+max(w.box.Height-2, 0)
	for _, l := range slices.Backward(labels) {
		text := " " + l[1] + " "
		x -= m.method.StringWidth(text)
		w.buttons = append(w.buttons, footButton{"tour:" + l[0], text, Rect{x, y, m.method.StringWidth(text), 1},
			target{kind: onTour, action: l[0], name: l[1], tip: tourTips[l[1]], tipKey: tourKeys[l[0]]}})
		x--
	}
	return w
}

// besides places a window of the given size below hole, else above or right of it, so that it stays in sight.
func besides(hole Rect, width, height, cols, rows int) Rect {
	r := Rect{max(min(hole.X, cols-width), 0), hole.Y + hole.Height, width, height}
	switch {
	case r.Y+height <= rows:
	case hole.Y >= height:
		r.Y = hole.Y - height
	default:
		r.Y = max(min(hole.Y, rows-height), 0)
		if hole.X+hole.Width+width <= cols {
			r.X = hole.X + hole.Width
		} else {
			r.Y = max(rows-height, 0)
		}
	}
	return r
}

// placeTour has all places of the screen below a shield, so that they are found and nothing reaches them.
func (m *Model) placeTour(add func(Surface, target)) {
	var shown []Surface
	m.placeParts(m.layout(), func(s Surface, t target) {
		shown = append(shown, s)
		add(s, t)
	})
	add(Surface{ID: "tourshield", Rect: Rect{0, 0, m.width, m.height}}, target{kind: onTour})
	w := m.tourWindow(shown)
	add(Surface{ID: "tourbox", Rect: w.box}, target{kind: onTour})
	for _, b := range w.buttons {
		add(Surface{ID: b.id, Rect: b.at}, b.target)
	}
}

// drawTour dims the screen but for the place of the stop and draws its window.
func (m *Model) drawTour(c *canvas, cursor *tea.Cursor) *tea.Cursor {
	if !m.touring() {
		return cursor
	}
	w := m.tourWindow(m.router.surfaces)
	if !w.found {
		return nil
	}
	t := look.Current()
	for y := range m.height {
		for x := range m.width {
			cell := c.CellAt(x, y)
			if cell == nil || cell.Width == 0 {
				continue
			}
			lit := *cell
			if w.stop.hole.contains(x, y) {
				lit.Style = t.ButtonAccent // shows without colors too
			} else {
				lit.Style.Attrs |= uv.AttrFaint
			}
			c.Buffer.SetCell(x, y, &lit)
		}
	}
	m.drawTourWindow(c, w)
	return nil
}

func (m *Model) drawTourWindow(c *canvas, w tourWindow) {
	t, b := look.Current(), w.box
	c.ClearArea(uv.Rect(b.X, b.Y, b.Width, b.Height))
	drawBox(c, b, t.Focus)
	x, width, foot := b.X+2, b.Width-4, b.Y+max(b.Height-2, 0)
	for i, line := range append([]string{w.stop.title}, w.lines...) {
		style := uv.Style{}
		if i == 0 {
			style.Attrs = uv.AttrBold
		}
		if y := b.Y + 1 + i; y < foot {
			c.line(x, y, width, span{line, style})
		}
	}
	c.text(x, foot, m.method.StringWidth(w.count), w.count, t.Quiet)
	for _, button := range w.buttons {
		style := t.Button
		if button.target.action == "next" {
			style = t.ButtonAccent
		}
		c.text(button.at.X, button.at.Y, button.at.Width, button.label, style)
	}
}
