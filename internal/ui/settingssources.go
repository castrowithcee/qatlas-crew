package ui

import (
	"strconv"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The section Snippets: the panel of the sources above and the rows of crew
// below it. The keyboard is in one of them.

const sectionSnippets = "Snippets"

func (p *settingsPage) snippets() bool {
	return !p.searching() && settingsSections[p.section].name == sectionSnippets
}

// splitSources leaves the lower lines of the body to the rows and the rest to the panel.
func (p *settingsPage) splitSources(l *settingsLayout) {
	l.lines = append([]settingsLine{{}}, l.lines...) // apart from the panel
	rows := min(len(l.lines), (l.body.Height+1)/2)
	l.panel = Rect{l.body.X, l.body.Y, max(l.body.Width-1, 0), l.body.Height - rows}
	l.body.Y, l.body.Height = l.body.Y+l.panel.Height, rows
}

func (p *settingsPage) focusSources(m *Model, in bool) {
	p.inSources = in
	m.sources.panel.SetFocused(in)
	m.relayout()
}

// sourcesKey takes a key for the panel and reports whether it did. Up and down
// lead into it, up above its first button and esc out of it.
func (p *settingsPage) sourcesKey(m *Model, k tea.Key) bool {
	if !m.sources.open {
		return false
	}
	up := k.Code == tea.KeyUp || k.Code == tea.KeyKpUp
	if !p.inSources {
		if !up && k.Code != tea.KeyDown && k.Code != tea.KeyKpDown {
			return false
		}
		p.focusSources(m, true)
		return true
	}
	act, handled := m.sources.panel.Update(tea.KeyPressMsg(k))
	switch {
	case act == tui.ActionBack:
		m.closePopup()
	case !handled && up:
		p.focusSources(m, false)
	}
	m.relayout()
	return true
}

func (p *settingsPage) sourcesGesture(m *Model, g Gesture) {
	if !m.sources.open {
		return
	}
	panel, r := m.sources.panel, p.layout(m).panel
	if g.Kind == WheelStep {
		if !g.Sideways {
			p.wheelSources(m, r, g.Steps)
		}
		return
	}
	_, targets := m.sourcesView(r.Width, r.Height)
	targets = tui.OffsetTargets(targets, r.X, r.Y)
	switch {
	case m.grip.Kit(targets, g, g.X, g.Y):
	case clicked(g):
		p.focusSources(m, true)
		hit := tui.NewMouseMap(targets, true, nil).Handle(tea.MouseClickMsg(mouseAt(g, g.X, g.Y)))
		if act, _ := panel.Click(hit); act == tui.ActionBack {
			m.closePopup()
		}
	}
	m.relayout()
}

// wheelSources scrolls the panel, and at its end the rows of the page below it.
func (p *settingsPage) wheelSources(m *Model, r Rect, steps int) {
	// The panel does not say whether it is at its end.
	before, _ := m.sourcesView(r.Width, r.Height)
	m.sources.panel.Wheel(steps)
	if after, _ := m.sourcesView(r.Width, r.Height); after == before {
		p.scroll(m, steps*wheelRows)
		return
	}
	m.relayout()
}

// placeSourceTips lays a surface over each button of the panel, for its tooltip.
func (p *settingsPage) placeSourceTips(m *Model, r Rect, add func(Surface, target)) {
	if !m.sources.open {
		return
	}
	_, targets := m.sourcesView(r.Width, r.Height)
	for i, t := range tui.OffsetTargets(targets, r.X, r.Y) {
		if tip := sourceTip(t.Item); tip != "" {
			add(Surface{ID: "sources:" + strconv.Itoa(i), Rect: Rect{t.Rect.X, t.Rect.Y, t.Rect.Width, t.Rect.Height}},
				target{kind: onItem, action: "sources", tip: tip})
		}
	}
}

func (p *settingsPage) drawSources(m *Model, c *canvas, r Rect) {
	if r.Width <= 0 || r.Height <= 0 {
		return
	}
	if !m.sources.open {
		if m.sources.err != nil {
			for i, line := range wrapped(m, clean(m.sources.err.Error(), false), r.Width) {
				c.line(r.X, r.Y+i, r.Width, span{line, uv.Style{}})
			}
		}
		return
	}
	view, _ := m.sourcesView(r.Width, r.Height)
	drawStyled(c, r, look.Dimmed(view))
	m.markIcons(c, r, look.IconNames()...)
}
