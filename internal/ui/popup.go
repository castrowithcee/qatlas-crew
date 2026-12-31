package ui

import (
	"cmp"
	"strconv"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
	"github.com/castrowithcee/qatlas-crew/internal/ui/menu"
)

// overlay is a menu or dialog over everything else. It has the keyboard and the
// mouse until it closes.
type overlay interface {
	key(m *Model, k tea.Key)
	paste(m *Model, text string)
	place(m *Model, add func(Surface, target))
	gesture(m *Model, t target, g Gesture)
	draw(m *Model, c *canvas) *tea.Cursor
	// gone reports that what it is about no longer exists.
	gone(m *Model) bool
}

func (m *Model) show(p overlay) {
	m.commitRename()
	m.pop = p
	m.relayout()
}

func (m *Model) closePopup() {
	m.pop = nil
	m.relayout()
}

func (m *Model) checkPopup() {
	for m.pop != nil && m.pop.gone(m) {
		m.pop = beneath(m.pop)
	}
}

// beneath is what comes back when p closes, nil for the screen.
func beneath(p overlay) overlay {
	switch p := p.(type) {
	case *contextMenu:
		return p.under
	case *dialog:
		return p.under
	case *secretAsk:
		return p.under
	}
	return nil
}

// overlayGesture handles the folder picker, the open menu or dialog and what
// opens the global menu.
func (m *Model) overlayGesture(t target, g Gesture) {
	if m.grip.Own(m.overBars(), g, g.X, g.Y) {
		return
	}
	switch {
	case t.kind == onTour:
		m.tourGesture(t, g)
	case t.kind == onSwitch || t.kind == onBack || t.kind == onModeKey:
		m.footGesture(t, g)
	case t.kind == onPick || t.kind == onPicker || t.kind == onAway:
		m.pickerGesture(t, g)
	case t.kind == onMenu:
		if clicked(g) {
			m.globalMenu(g.X, g.Y)
		}
	case m.pop != nil:
		p := m.pop
		p.gesture(m, t, g)
		m.copyOnRelease(p, g)
	}
}

// entry is a line of a menu.
type entry struct {
	label string
	run   func(*Model)
	key   string       // shown at its right, as bound when the menu opened
	as    string       // the label of its action in the table of icons, if not label
	icon  tui.IconName // in place of the one from there
}

// sep is a line between two groups of a menu.
var sep = entry{}

// contextMenu is a menu with what its lines do.
type contextMenu struct {
	menu    menu.Menu
	entries []entry
	icons   []tui.IconName
	lost    func(*Model) bool // its object is gone, nil if it has none
	under   overlay           // what comes back when it closes, nil for the screen
}

func (m *Model) openMenu(x, y int, lost func(*Model) bool, entries []entry) {
	m.openMenuOver(nil, x, y, lost, entries)
}

func (m *Model) openMenuOver(under overlay, x, y int, lost func(*Model) bool, entries []entry) {
	c := &contextMenu{menu: menu.Menu{X: x, Y: y, Method: m.method}, lost: lost, under: under}
	styles, cut := m.iconStyles(), false
	for _, e := range entries {
		if e.label == "" {
			cut = len(c.entries) > 0
			continue
		}
		name := cmp.Or(e.icon, look.ActionIcon(cmp.Or(e.as, e.label)))
		c.entries, c.icons = append(c.entries, e), append(c.icons, name)
		c.menu.Labels = append(c.menu.Labels, e.label)
		c.menu.Icons = append(c.menu.Icons, styles.Icon(name))
		c.menu.Keys = append(c.menu.Keys, e.key)
		c.menu.Cuts, cut = append(c.menu.Cuts, cut), false
	}
	if len(c.entries) > 0 {
		m.show(c)
	}
}

func (c *contextMenu) gone(m *Model) bool { return c.lost != nil && c.lost(m) }

func (c *contextMenu) close(m *Model) {
	m.pop = c.under
	m.relayout()
}

func (c *contextMenu) paste(*Model, string) {}

// choose closes the menu and then does what line i says.
func (c *contextMenu) choose(m *Model, i int) {
	c.close(m)
	run := c.entries[i].run
	m.client.Ordered(func() {
		if !c.gone(m) {
			run(m)
		}
	})
}

func (c *contextMenu) key(m *Model, k tea.Key) {
	if k.Code != tea.KeyEscape && c.menu.Reveal(m.width, m.height) {
		m.relayout()
		return
	}
	switch k.Code {
	case tea.KeyEscape:
		c.close(m)
	case tea.KeyEnter, tea.KeyKpEnter:
		c.choose(m, c.menu.At)
	case tea.KeyUp, tea.KeyKpUp:
		c.menu.Move(-1)
		m.relayout()
	case tea.KeyDown, tea.KeyKpDown:
		c.menu.Move(1)
		m.relayout()
	}
}

func (c *contextMenu) place(m *Model, add func(Surface, target)) {
	b := c.menu.Box(m.width, m.height)
	add(Surface{ID: "outside", Rect: Rect{0, 0, m.width, m.height}}, target{kind: onOutside})
	add(Surface{ID: "popup", Rect: Rect(b)}, target{kind: onPopup})
	c.menu.Rows(m.width, m.height, func(i int, r menu.Rect) {
		add(Surface{ID: "item:" + strconv.Itoa(i), Rect: Rect(r)}, target{kind: onItem, row: i})
	})
}

func (c *contextMenu) gesture(m *Model, t target, g Gesture) {
	switch {
	case g.Kind == WheelStep && !g.Sideways:
		c.menu.Wheel(g.Steps * wheelRows)
		m.relayout()
	case g.Kind == Hover && t.kind == onItem:
		c.menu.At, m.dirty = t.row, true
	case g.Kind == Click && t.kind == onOutside:
		c.close(m)
	case clicked(g) && t.kind == onItem:
		c.choose(m, t.row)
	}
}

func (c *contextMenu) draw(m *Model, to *canvas) *tea.Cursor {
	if c.under != nil {
		c.under.draw(m, to)
	}
	now := look.Current()
	c.menu.Draw(to, m.width, m.height, menu.Styles{Frame: now.Focus, Selected: now.Selected, Key: now.Quiet,
		SelectedKey: now.OnSelected(now.Quiet),
		Chars:       look.FrameChars(look.Styles())})
	m.markIcons(to, Rect(c.menu.Box(m.width, m.height)), c.icons...)
	return nil
}
