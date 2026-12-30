package git

import (
	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/diffview"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// compared is the view of the tab for diffs that shows two files compared outside of git. It asks for nothing.
type compared struct {
	pane
	shown diffview.Compared
}

func (a *Area) newCompared(shown diffview.Compared) *compared {
	c := &compared{pane: a.newPane(nil, nil, nil), shown: shown}
	c.doc.revision = "compared" // so that it does not say that it loads
	c.diff.Set(shown.Diff)
	return c
}

func (c *compared) name() string { return "" }

func (c *compared) refresh() {}

func (c *compared) draw(g *page, _ bool) {
	g.text(c.a.styles, tui.StyleHint, "- "+c.shown.Left)
	g.text(c.a.styles, tui.StyleHint, "+ "+c.shown.Right)
	c.drawDiff(g, 0, g.width, "")
}

func (c *compared) actions(int) (out []look.Action) {
	for _, one := range c.choices() {
		if id, ok := one.Msg.(string); ok {
			out = append(out, look.Action{ID: id, Label: one.Label})
		}
	}
	return out
}

func (c *compared) way(int) string { return "" }

func (c *compared) press(id string) { c.pressDiff(id) }

func (c *compared) key(msg tea.KeyPressMsg) (done bool) {
	s := msg.String()
	if !c.hunkKey(s) {
		c.diffKey(s)
	}
	return s == "esc"
}

func (c *compared) gesture(g ui.Gesture) {
	switch {
	case g.Kind == ui.WheelStep && g.Sideways:
		c.diff.Sideways(g.Steps)
	case g.Kind == ui.WheelStep:
		c.diff.Scroll(g.Steps * tui.WheelTextLines)
	case drags(g):
		c.drag(g)
	case g.Kind == ui.Click && g.Button == ui.Left:
		c.clickDiff(g.LX, g.LY)
	}
}

func (c *compared) longPressAt(int, int) bool { return false }

func (c *compared) hoverAt(int, int) (ui.Rect, bool) { return ui.Rect{}, false }

func (c *compared) choices() []ui.Choice {
	return c.diffChoices(func(label, do string) ui.Choice { return ui.Choice{Label: label, Msg: do} })
}

func (c *compared) more() []ui.Choice { return nil }

func (c *compared) take(tea.Msg) {}

func (c *compared) typing() bool { return false }
