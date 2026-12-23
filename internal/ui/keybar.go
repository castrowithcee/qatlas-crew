package ui

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// keyBarDelay is how long the prefix waits for its second key before the bar
// shows, so that who knows the key never sees it.
const keyBarDelay = 300 * time.Millisecond

var (
	keyBarStyle = uv.Style{Fg: frameColor, Attrs: uv.AttrReverse}
	keyBarKey   = uv.Style{Fg: frameColor, Attrs: uv.AttrReverse | uv.AttrBold}
)

// keyBar is the bar with the most important keys after the prefix.
type keyBar struct {
	shows bool
	n     int // counts prefixes, so that a late wait leaves a newer one alone
}

type keyBarMsg struct{ n int }

func (k keyBarMsg) fire(m *Model) {
	if m.prefix && k.n == m.keys.n {
		m.keys.shows = true
		m.relayout()
	}
}

// startPrefix waits for the key after the prefix.
func (m *Model) startPrefix() {
	m.prefix = true
	m.keys.n++
	n := m.keys.n
	m.later = append(m.later, m.after(keyBarDelay, func(time.Time) tea.Msg { return keyBarMsg{n} }))
}

func (m *Model) endPrefix() {
	m.prefix = false
	if m.keys.shows {
		m.keys.shows = false
		m.relayout()
	}
}

// barActions are the actions of the bar in its order. Those without a key and
// those that would do nothing now are left out.
var barActions = []struct{ action, label string }{
	{"settings", "Settings"}, {actNewTab, "New tab"}, {actClosePane, "Close pane"},
	{actSplitRight, "Split right"}, {actSplitDown, "Split down"}, {actZoom, "Zoom"},
	{"toggle_sidebar", "Sidebar"}, {"cycle_area", "Next area"}, {"workspace_picker", "Spaces"},
	{"goto", "Go to"}, {actPrompt, "Edit prompt"}, {"help", "All keys"}, {actDetach, "Detach"},
}

// actPrompt stands for the key of the prompt editor, which is no action of the
// keymap.
const actPrompt = "prompt"

// barButton is a button of the bar. Without an action it only closes it.
type barButton struct {
	key, label, action string
	at                 Rect
}

// useful reports that an action of the bar would do something now.
func (m *Model) useful(action string) bool {
	_, tab := m.client.Tab()
	switch {
	case tab == nil:
		return action == actDetach
	case action == actZoom:
		return len(tab.PaneIDs()) > 1
	case action == "toggle_sidebar":
		return m.sideWidth() > 0
	case action == "cycle_area":
		return len(m.available()) > 0
	case action == actPrompt:
		return !m.areaHasKeys() && editsPrompt(m.client.Pane(m.client.Focused()).Agent)
	}
	return !slices.ContainsFunc(config.Actions, func(a config.Action) bool { return a.Name == action && a.Hidden })
}

// barKey is the key of an action after the prefix, else one that works alone
// and after the prefix as well. It is empty if there is none.
func (m *Model) barKey(action string) string {
	var keys []config.Bound
	bound := m.keymap().Bound
	if action == actPrompt {
		bound = []config.Bound{{Target: config.Target{Action: actPrompt}, Key: m.promptKey()}}
	}
	for _, b := range bound {
		_, other := m.keymap().Prefixed(b.Key) // which goes first after the prefix
		if b.Action == action && (b.Prefix || !other) {
			keys = append(keys, b)
		}
	}
	if len(keys) == 0 {
		return ""
	}
	return slices.MinFunc(keys, func(a, b config.Bound) int {
		if a.Prefix != b.Prefix {
			if a.Prefix {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(len(a.Key), len(b.Key)), strings.Compare(a.Key, b.Key))
	}).Key
}

// keyBarLayout returns where the bar is, at the bottom of the screen, and its
// buttons. Below its line they go on in as many rows as they need.
func (m *Model) keyBarLayout() (Rect, []barButton) {
	over := m.pop != nil || m.float != nil || m.prompt != nil || m.picker != nil
	if !m.keys.shows || over || m.width < 3 || m.height < 2 {
		return Rect{}, nil
	}
	var buttons []barButton
	for _, a := range barActions {
		if key := m.barKey(a.action); key != "" && m.useful(a.action) {
			buttons = append(buttons, barButton{key: key, label: a.label, action: a.action})
		}
	}
	buttons = append(buttons, barButton{key: "esc", label: "Close"})
	x, row := 1, 1
	for i := range buttons {
		b := &buttons[i]
		w := min(m.method.StringWidth(b.key+b.label)+3, m.width-2)
		if x > 1 && x+w > m.width-1 {
			x, row = 1, row+1
		}
		b.at = Rect{x, row, w, 1}
		x += w + 1
	}
	bottom := m.keyBarBottom()
	box := Rect{0, max(bottom-row-1, 0), m.width, min(row+1, m.height)}
	for i := range buttons {
		buttons[i].at.Y += box.Y
	}
	return box, slices.DeleteFunc(buttons, func(b barButton) bool { return b.at.Y >= m.height })
}

// keyBarBottom is the row below the bar: the status line stays in sight under it.
func (m *Model) keyBarBottom() int {
	if status := m.layout().status; status.Height > 0 {
		return status.Y
	}
	return m.height
}

func (m *Model) keyBarBox() Rect {
	box, _ := m.keyBarLayout()
	return box
}

func (m *Model) placeKeyBar(add func(Surface, target)) {
	box, buttons := m.keyBarLayout()
	if box.Height == 0 {
		return
	}
	add(Surface{ID: "keys:outside", Rect: Rect{0, 0, m.width, m.height}}, target{kind: onKeyBarAway})
	add(Surface{ID: "keys", Rect: box}, target{kind: onKeyBar, row: -1})
	for i, b := range buttons {
		add(Surface{ID: "keys:" + strconv.Itoa(i), Rect: b.at}, target{kind: onKeyBar, row: i, action: b.action})
	}
}

func (m *Model) keyBarGesture(t target, g Gesture) {
	switch {
	case t.kind == onKeyBarAway && g.Kind == Click:
		m.endPrefix()
	case t.kind == onKeyBar && t.row >= 0 && clicked(g):
		m.endPrefix()
		m.barAction(t.action)
	}
}

func (m *Model) barAction(action string) {
	switch action {
	case "":
	case actPrompt:
		m.toFocused(func(id state.ID) { m.openPrompt(id, nil) })
	default:
		m.do(action)
	}
}

func (m *Model) drawKeyBar(c *canvas) {
	box, buttons := m.keyBarLayout()
	if box.Height == 0 {
		return
	}
	c.ClearArea(uv.Rect(box.X, box.Y, box.Width, box.Height))
	c.rule(Rect{box.X, box.Y, box.Width, 1}, uv.Style{Fg: focusColor})
	for _, b := range buttons {
		c.line(b.at.X, b.at.Y, b.at.Width, span{" " + b.key, keyBarKey}, span{" " + b.label + " ", keyBarStyle})
	}
}
