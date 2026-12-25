package git

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	findSign = "Find: "
	findItem = "find-field"
)

// finder narrows the list of the changes to the paths that hold its text.
type finder struct {
	query   line.Line
	finding bool // the field is shown
	editing bool // and has the keyboard
}

func (c *changes) startFind() { c.finding, c.editing = true, true }

func (c *changes) stopFind() {
	c.finder = finder{}
	c.refilter()
}

// found are the changes the field lets through.
func (c *changes) found() []api.GitChange {
	want := strings.ToLower(c.query.String())
	if want == "" {
		return c.status.Changes
	}
	return slices.DeleteFunc(slices.Clone(c.status.Changes), func(ch api.GitChange) bool {
		return !strings.Contains(strings.ToLower(ch.Path), want)
	})
}

func (c *changes) refilter() {
	if c.loaded {
		c.took(c.status)
	}
}

// findKey takes a key while the field has the keyboard.
func (c *changes) findKey(msg tea.KeyPressMsg) {
	switch s := msg.String(); s {
	case "esc":
		c.stopFind()
	case "enter":
		c.editing = false
	case "up", "down", "pgup", "pgdown":
		by, _ := step(s, c.layout.listRows, len(c.entries))
		c.move(by)
	default:
		before := c.query.String()
		c.query.Key(tea.Key(msg), c.a.host)
		if c.query.String() != before {
			c.refilter()
		}
	}
}

func (c *changes) drawFind(g *page, focused bool) {
	if !c.finding {
		return
	}
	styles := c.a.styles
	room := max(g.width-len(findSign), 0)
	text, column := look.Field(&c.query, room, focused && c.editing, styles, tui.StyleText)
	if focused && c.editing {
		g.cursor = tea.NewCursor(min(len(findSign)+column, max(g.width-1, 0)), len(g.lines))
	}
	g.targets = append(g.targets, tui.Target{
		Rect: tui.Rect{Y: len(g.lines), Width: g.width, Height: 1}, Zone: tui.ZoneRows, Item: findItem,
	})
	g.lines = append(g.lines, styles.Truncate(styles.Render(tui.StyleKey, findSign)+text, g.width))
}

// inFind lets the left button put the cursor into the field and select there, and reports whether it did.
func (c *changes) inFind(g ui.Gesture) bool {
	_, y := g.Origin()
	if !c.finding || y != c.layout.top-1 || !ui.LineGesture(&c.query, g, len(findSign), look.FieldWidth) {
		return false
	}
	c.editing = true
	return true
}
