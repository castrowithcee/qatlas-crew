// The size and place of a popup follow herdr (src/popup_size.rs), Copyright
// herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package ui

import (
	"cmp"
	"strconv"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/notify"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	minFloatWidth  = 6
	minFloatHeight = 4
)

// floating is the popup of an own command. It has the keyboard and the mouse
// until it closes.
type floating struct {
	pane          state.ID // empty until the server has answered
	title         string
	width, height config.PopupSize
	room          api.Size // told to the server
}

func commandLabel(c config.CustomCommand) string { return cmp.Or(c.Description, c.Command) }

// runCommand runs own command number n in the folder of the focused pane.
func (m *Model) runCommand(n int) {
	list := m.keymap().Commands
	if n < 1 || n > len(list) {
		return
	}
	c := list[n-1]
	req := api.CommandRun{Pane: m.client.Focused(), Type: c.Type, Command: c.Command, Label: commandLabel(c)}
	switch c.Type {
	case config.CommandPane:
		m.toTerminal()
	case config.CommandPopup:
		m.openFloat(c, req)
		return
	}
	m.client.RunCommand(req, func(_ api.CommandStarted, err error) {
		if err != nil {
			m.commandFailed(req.Label, reason(err))
		}
	})
}

func (m *Model) openFloat(c config.CustomCommand, req api.CommandRun) {
	f := &floating{title: commandLabel(c), width: c.Width, height: c.Height}
	outer := f.outer(m.width, m.height, m.narrow())
	if outer.Width < minFloatWidth || outer.Height < minFloatHeight {
		m.commandFailed(req.Label, "the window is too small")
		return
	}
	m.leaveMode()
	m.commitRename()
	m.clearSelection()
	f.room = api.Size{Cols: outer.Width - 2, Rows: outer.Height - 2}
	req.Cols, req.Rows = f.room.Cols, f.room.Rows
	m.float = f
	at := m.client.Client // the popup is to go there, also when another machine shows
	at.RunCommand(req, func(out api.CommandStarted, err error) {
		switch {
		case m.float != f: // closed meanwhile
			if err == nil {
				at.Send(api.MethodPopupClose, api.Target{ID: out.Pane})
			}
			return
		case err != nil:
			m.float = nil
			m.commandFailed(req.Label, reason(err))
		default:
			f.pane = out.Pane
		}
		m.relayout()
	})
	m.relayout()
}

// commandFailed tells briefly that a command did not work.
func (m *Model) commandFailed(label, why string) {
	m.alerts.toasts.Add(m.now(), notify.Toast{Title: "Command failed: " + label, Body: why})
	m.tellDue()
	m.relayout()
}

func (m *Model) commandsEnded(c *client.Client) {
	for _, e := range c.CommandsEnded() {
		switch {
		case e.Pane == "":
			m.commandFailed(e.Text, "exit status "+strconv.Itoa(e.Code))
		case c == m.client.Client && m.float != nil && m.float.pane == e.Pane:
			m.float = nil
		}
	}
}

func (m *Model) closeFloat() {
	if id := m.float.pane; id != "" {
		m.client.Send(api.MethodPopupClose, api.Target{ID: id})
	}
	m.float = nil
	m.relayout()
}

// outer is the frame of the popup, centred, half of the screen unless set.
// The narrow view has no room for half a screen, so it takes all unless set.
func (f *floating) outer(width, height int, narrow bool) Rect {
	part := 2
	if narrow {
		part = 1
	}
	w := min(max(cmp.Or(f.width.Of(width), width/part), minFloatWidth), width)
	h := min(max(cmp.Or(f.height.Of(height), height/part), minFloatHeight), height)
	return Rect{(width - w) / 2, (height - h) / 2, w, h}
}

func (f *floating) tile(width, height int, narrow bool) tile {
	r := f.outer(width, height, narrow)
	return tile{id: f.pane, outer: r, inner: Rect{r.X + 1, r.Y + 1, max(r.Width-2, 0), max(r.Height-2, 0)}, focused: true}
}

func (m *Model) floatTile() tile {
	t := m.float.tile(m.width, m.height, m.narrow())
	if m.float.pane != "" {
		t.screen = m.client.Screen(m.float.pane)
	}
	return t
}

// checkFloat tells the server when the room of the popup changes.
func (m *Model) checkFloat() {
	f := m.float
	if f == nil || f.pane == "" {
		return
	}
	t := m.floatTile()
	if room := (api.Size{Cols: max(t.inner.Width, 1), Rows: max(t.inner.Height, 1)}); room != f.room {
		f.room = room
		m.client.SendLatest("popup", api.MethodPopupResize, api.PopupSize{Pane: f.pane, Cols: room.Cols, Rows: room.Rows})
	}
}

// toFloat runs fn with the pane of the popup once the server has named it.
func (m *Model) toFloat(fn func(state.ID)) {
	f := m.float
	m.client.Ordered(func() {
		if m.float == f && f.pane != "" {
			fn(f.pane)
		}
	})
}

// floatKey gives every key to the popup, if one is open.
func (m *Model) floatKey(k hostKey) bool {
	if m.float == nil || m.pop != nil {
		return false
	}
	if k.IsRepeat && m.swallowed[k.Code] {
		return true // still the key that opened it
	}
	if m.imageKey(k) {
		return true
	}
	delete(m.swallowed, k.Code)
	m.toFloat(func(id state.ID) { m.giveKey(id, k, false) })
	return true
}

func (m *Model) floatRelease(k hostKey) bool {
	if m.float == nil || m.pop != nil {
		return false
	}
	m.toFloat(func(id state.ID) { m.giveKey(id, k, true) })
	return true
}

func (m *Model) floatPaste(text string) { m.toFloat(func(id state.ID) { m.pasteInto(id, text) }) }

func closeBox(outer Rect) Rect { return Rect{outer.X + outer.Width - 4, outer.Y, 3, 1} }

func (m *Model) placeFloat(add func(Surface, target)) {
	t := m.floatTile()
	add(Surface{ID: "floataway", Rect: Rect{0, 0, m.width, m.height}}, target{kind: onFloatAway})
	wants := t.screen != nil && t.screen.Mouse != proto.MouseOff
	add(Surface{ID: "float", Rect: t.inner, Passthrough: wants, PassRight: true}, target{kind: onFloat, tile: t})
	add(Surface{ID: "floatclose", Rect: closeBox(t.outer)}, target{kind: onFloatClose})
}

func (m *Model) floatGesture(t target, g Gesture) {
	switch {
	case t.kind == onFloatClose && clicked(g):
		m.closeFloat()
	case t.kind != onFloat:
	case g.Kind == Forward:
		m.sendMouse(t.tile, g.Event, g.LX, g.LY)
	case g.Kind == WheelStep:
		m.sendMouse(t.tile, Event{Kind: Wheel, Steps: g.Steps, Sideways: g.Sideways, Mods: g.Mods}, g.LX, g.LY)
	}
}

func (m *Model) drawFloat(c *canvas) *tea.Cursor {
	t := m.floatTile()
	r, style := t.outer, look.Current().Focus
	for y := r.Y; y < r.Y+r.Height; y++ {
		for x := r.X; x < r.X+r.Width; x++ {
			c.SetCell(x, y, &uv.EmptyCell)
		}
	}
	drawBox(c, r, style)
	style.Attrs = uv.AttrBold
	c.text(r.X+2, r.Y, max(r.Width-7, 0), clean(m.float.title, false), style)
	at := closeBox(r)
	c.text(at.X, at.Y, at.Width, " × ", look.Current().Button)
	if t.screen == nil {
		return nil
	}
	if info := m.client.Pane(t.id); info.Status == api.StatusFailed {
		drawMessage(c, t.inner, "This program could not start: "+clean(info.Error, true))
		return nil
	}
	drawScreen(c, t)
	m.placeImages(c, []tile{t})
	return m.cursor([]tile{t})
}
