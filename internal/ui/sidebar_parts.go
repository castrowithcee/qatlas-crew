// The places of the parts follow herdr (src/ui/sidebar.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package ui

import (
	"math"
	"strconv"

	"github.com/castrowithcee/qatlas-crew/internal/config"
)

// sideParts is where the parts of the sidebar are. Its last column is the edge.
// A part that does not show is empty.
type sideParts struct {
	tabs                   Rect // the row of the two tabs
	spacesHead, agentsHead Rect // the headings of stacked lists
	spaces, agents         Rect
	sort                   Rect // the row of the sort button
	split                  Rect // the line between stacked lists
	add, menu              Rect // menu opens the global menu
	toggle, edge           Rect
	strip, splits          bool // splits: the line between them can move
}

// at is the rows y to y+height of the sidebar, left of its edge.
func at(r Rect, y, height int) Rect {
	return Rect{r.X, r.Y + y, r.Width - 1, max(min(height, r.Height-y), 0)}
}

func (s *Sidebar) parts(r Rect) sideParts {
	p := sideParts{strip: s.Hidden}
	if s.Hidden {
		s.stripParts(&p, r)
		return p
	}
	// The toggle takes the whole last row, the edge included.
	p.toggle = Rect{r.X, r.Y + r.Height - 1, r.Width, min(r.Height, 1)}
	p.edge = Rect{r.X + r.Width - 1, r.Y, 1, max(r.Height-1, 0)}
	foot := max(r.Height-1, 0)
	var menuRow Rect
	if foot >= 2 {
		foot--
		menuRow = at(r, foot, 1)
	}
	stacked := s.settings().Content == config.SidebarStacked && r.Height >= stackedLeast
	if stacked {
		s.stackedParts(&p, r, foot)
	} else {
		s.tabbedParts(&p, r, foot)
		if !s.Agents {
			p.add = menuRow
		}
	}
	s.buttonParts(&p, menuRow)
	return p
}

// buttonParts puts the buttons for a new space and the menu side by side.
func (s *Sidebar) buttonParts(p *sideParts, menuRow Rect) {
	left := menuRow.X
	if p.add.Height > 0 {
		p.add.Width = min(len(newSpaceLabel), p.add.Width)
		if p.add.Y == menuRow.Y {
			left += p.add.Width + 1
		}
	}
	if menuRow.Height > 0 {
		width := min(len([]rune(s.menuLabel())), menuRow.X+menuRow.Width-left)
		p.menu = Rect{left, menuRow.Y, max(width, 0), 1}
	}
}

func (s *Sidebar) tabbedParts(p *sideParts, r Rect, foot int) {
	p.tabs = at(r, 0, min(foot, 1))
	if !s.Agents {
		p.spaces = at(r, 1, foot-1)
		return
	}
	top := 1
	if foot >= 3 {
		p.sort, top = at(r, 1, 1), 2
	}
	p.agents = at(r, top, foot-top)
}

func (s *Sidebar) stackedParts(p *sideParts, r Rect, foot int) {
	top := int(math.Round(float64(r.Height) * s.split()))
	top = min(max(top, 3), r.Height-6)
	p.splits = true
	p.spacesHead, p.spaces = at(r, 0, 1), at(r, 1, top-2)
	p.add, p.split = at(r, top-1, 1), at(r, top, 1)
	p.agentsHead, p.sort = at(r, top+1, 1), at(r, top+2, 1)
	p.agents = at(r, top+3, foot-top-3)
}

// stripParts is a hidden sidebar: the list of the tab, the menu and a button of
// some rows to bring it back.
func (s *Sidebar) stripParts(p *sideParts, r Rect) {
	height := min(r.Height, stripToggle)
	foot := r.Height - height
	p.toggle = Rect{r.X, r.Y + foot, r.Width, height}
	p.edge = Rect{r.X + r.Width - 1, r.Y, 1, foot}
	if foot > 1 {
		foot--
		p.menu = at(r, foot, 1)
	}
	if s.Agents {
		p.agents = at(r, 0, foot)
	} else {
		p.spaces = at(r, 0, foot)
	}
}

func (s *Sidebar) menuLabel() string {
	if s.newVersion() != "" {
		return newMenuLabel
	}
	return menuLabel
}

func (m *Model) tabLabels() (spaces, agents string) {
	return "Spaces " + strconv.Itoa(len(m.client.Spaces())), "Agents " + strconv.Itoa(len(m.agentEntries()))
}

// sideTabs splits the row of the tabs: in halves, unless a label needs more.
func (m *Model) sideTabs(p sideParts) (spaces, agents Rect) {
	if p.tabs.Height == 0 {
		return Rect{}, Rect{}
	}
	a, b := m.tabLabels()
	w := p.tabs.Width
	left := min(max(w/2, len(a)), max(w-len(b), 0))
	spaces, agents = p.tabs, p.tabs
	spaces.Width, agents.X, agents.Width = left, p.tabs.X+left, w-left
	return spaces, agents
}
