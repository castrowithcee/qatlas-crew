package git

import (
	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// action is something a menu or a button of the view does.
type action struct {
	view *changes
	do   string
	path string
}

const (
	actionShow = "show"
	actionCopy = "copy"
)

func (c *changes) take(msg tea.Msg) {
	if m, ok := msg.(action); ok && m.view == c {
		switch m.do {
		case actionCopy:
			c.a.host.Copy(m.path)
		case actionShow:
			c.open()
		default:
			c.press(m.do)
		}
	}
}

// open turns to the diff of the selected entry.
func (c *changes) open() {
	if c.has {
		c.inDiff, c.opened = true, true
	}
}

func (c *changes) back() { c.inDiff, c.opened = false, false }

func (c *changes) key(msg tea.KeyPressMsg) (done bool) {
	switch s := msg.String(); s {
	case "n":
		c.diff.NextHunk(1)
	case "p":
		c.diff.NextHunk(-1)
	case "v":
		c.diff.Toggle()
	case "m":
		c.menu(1, c.layout.top+1)
	default:
		if c.inDiff && c.layout.wide || !c.layout.wide && c.opened {
			c.diffKey(s)
			return false
		}
		return c.listKey(s)
	}
	return false
}

func (c *changes) diffKey(s string) {
	switch s {
	case "esc", "backspace":
		c.back()
	case "up", "k":
		c.diff.Scroll(-1)
	case "down", "j":
		c.diff.Scroll(1)
	case "pgup":
		c.diff.Page(-1)
	case "pgdown", "space":
		c.diff.Page(1)
	case "home":
		c.diff.First()
	case "end":
		c.diff.Last()
	case "left":
		c.diff.Sideways(-1)
	case "right":
		c.diff.Sideways(1)
	}
}

func (c *changes) listKey(s string) (done bool) {
	switch s {
	case "esc":
		return true
	case "up", "k":
		c.move(-1)
	case "down", "j":
		c.move(1)
	case "pgup":
		c.move(-max(c.layout.listRows-1, 1))
	case "pgdown":
		c.move(max(c.layout.listRows-1, 1))
	case "home":
		c.move(-len(c.entries))
	case "end":
		c.move(len(c.entries))
	case "enter":
		c.open()
	}
	return false
}

// entryAt is the entry at x, y of the area.
func (c *changes) entryAt(x, y int) (index int, ok bool) {
	l := c.layout
	row := c.top + y - l.listTop
	if x >= l.listWidth || y < l.listTop || y >= l.listTop+l.listRows || row >= len(c.rows) {
		return 0, false
	}
	return c.rows[row].entry, c.rows[row].entry >= 0
}

func (c *changes) onDiff(x, y int) bool {
	l := c.layout
	return l.diffW > 0 && x >= l.diffX && x < l.diffX+l.diffW && y >= l.diffTop && y < l.diffTop+l.diffRows
}

func (c *changes) longPressAt(x, y int) bool {
	_, ok := c.entryAt(x, y)
	return ok || c.onDiff(x, y)
}

func (c *changes) gesture(g ui.Gesture) {
	left := g.Button == ui.Left
	switch {
	case g.Kind == ui.WheelStep:
		c.wheel(g)
	case g.Kind == ui.LongPress || g.Kind == ui.Click && g.Button == ui.Right:
		c.contextMenu(g.LX, g.LY)
	case left && (g.Kind == ui.DragStart || g.Kind == ui.DragMove || g.Kind == ui.DragEnd):
		c.drag(g)
	case left && (g.Kind == ui.Click || g.Kind == ui.DoubleClick):
		c.click(g.LX, g.LY)
	}
}

func (c *changes) wheel(g ui.Gesture) {
	l := c.layout
	overList := g.LX < l.listWidth
	switch {
	case g.Sideways && !overList:
		c.diff.Sideways(g.Steps)
	case g.Sideways:
	case overList:
		c.top = max(min(c.top+g.Steps*tui.WheelTextLines, len(c.rows)-l.listRows), 0)
	default:
		c.diff.Scroll(g.Steps * tui.WheelTextLines)
	}
}

// drag moves the scrollbar of the diff where it was taken.
func (c *changes) drag(g ui.Gesture) {
	l := c.layout
	if l.diffW > 0 && c.diff.OnBar(g.StartX-l.diffX-g.X+g.LX) && g.StartY-g.Y+g.LY >= l.diffTop {
		c.diff.Drag(g.LY - l.diffTop)
	}
}

func (c *changes) click(x, y int) {
	if id, ok := c.a.clicked(x, y); ok {
		c.press(id)
		return
	}
	if i, ok := c.entryAt(x, y); ok {
		c.choose(i)
		c.inDiff = false
		if !c.layout.wide {
			c.open()
		}
		return
	}
	if c.onDiff(x, y) {
		c.inDiff = true
		if c.diff.OnBar(x - c.layout.diffX) {
			c.diff.Drag(y - c.layout.diffTop)
		}
	}
}

func (c *changes) press(id string) {
	switch id {
	case buttonBack:
		c.back()
	case buttonNext:
		c.diff.NextHunk(1)
	case buttonSplit:
		c.diff.Toggle()
	case buttonActions:
		c.menu(1, c.layout.top+1)
	}
}

// contextMenu selects the entry under the pointer and opens the menu for it.
func (c *changes) contextMenu(x, y int) {
	if i, ok := c.entryAt(x, y); ok {
		c.choose(i)
		c.inDiff = false
		c.menu(x, y)
		return
	}
	if c.onDiff(x, y) {
		c.inDiff = true
		c.menu(x, y)
	}
}

// menu offers what can be done with the selected entry.
func (c *changes) menu(x, y int) {
	if !c.has {
		return
	}
	choice := func(label, do string) ui.Choice {
		return ui.Choice{Label: label, Msg: action{c, do, c.sel.path}}
	}
	var choices []ui.Choice
	if !c.inDiff {
		choices = append(choices, choice("Show diff", actionShow))
	}
	if !c.diff.Empty() {
		choices = append(choices, choice("Next change", buttonNext))
		if c.diff.CanSplit() {
			label := "Side by side"
			if c.diff.Split() {
				label = "Below each other"
			}
			choices = append(choices, choice(label, buttonSplit))
		}
	}
	choices = append(choices, choice("Copy path", actionCopy))
	if !c.layout.wide && c.opened {
		choices = append(choices, choice("Back", buttonBack))
	}
	c.a.host.OpenMenu(x, y, choices)
}
