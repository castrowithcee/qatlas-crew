// Which cells a hovered hyperlink covers follows herdr
// (src/client/shell/link_hover.rs), Copyright herdr contributors, licensed
// under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
	"cmp"
	"encoding/json"
	"slices"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-kit/browser"
)

// linkPress is a Ctrl+click that waits to learn whether there is a link. What
// the button does meanwhile is kept.
type linkPress struct {
	pane   state.ID
	events []Event
}

// askLink takes a Ctrl+press on a pane. A link or path there is opened, and the
// press reaches neither the program nor a selection.
func (m *Model) askLink(ev Event) bool {
	if ev.Kind != Press || ev.Button != Left || ev.Mods&api.ModCtrl == 0 || !m.mouseSettings().Capture {
		return false
	}
	s, ok := m.router.at(ev.X, ev.Y)
	t := m.targets[s.ID]
	if !ok || t.kind != onScreen || t.tile.screen == nil {
		return false
	}
	p := &linkPress{t.tile.id, []Event{ev}}
	m.link = p
	at, was := cell(t.tile, ev.X-t.tile.inner.X, ev.Y-t.tile.inner.Y), still(t.tile.screen)
	if path := m.pathsOf(t.tile.id).at(was, at); path != nil && m.findsPaths() {
		m.clickedLink(p, "", path)
		return true
	}
	m.client.Call(api.MethodPaneLink, at, func(res json.RawMessage, err error) {
		var out api.Link
		if err == nil && json.Unmarshal(res, &out) == nil && browser.Check(out.URL) == nil {
			m.clickedLink(p, out.URL, nil)
			return
		}
		m.findPath(was, at, func(path *api.PanePath) { m.clickedLink(p, "", path) })
	})
	return true
}

// clickedLink ends the wait of p with an address, a path or neither.
func (m *Model) clickedLink(p *linkPress, url string, path *api.PanePath) {
	if m.link != p {
		return
	}
	m.link = nil
	switch {
	case url == "" && path == nil:
		for _, held := range p.events {
			m.route(held)
		}
	case m.paths.left: // and no program gets the click, or the link would open twice
	case path != nil:
		m.openPath(p.pane, *path)
	default:
		m.follow(url)
	}
}

func openAddress(url string) error { return browser.Open(url, browser.Options{}) }

// follow opens an address. Where no browser can be shown, it is copied.
func (m *Model) follow(url string) {
	if err := m.open(url); err != nil {
		m.clip = url
	}
}

// OpenAddress implements Host.
func (h areaHost) OpenAddress(url string) {
	if !h.gone() {
		h.m.follow(url)
	}
}

// linkHover is the pointer while Ctrl is held, and what the server said about
// an address written in the text there.
type linkHover struct {
	on   bool
	x, y int // the pointer, kept also while off

	found  foundLink
	asking bool
}

// foundLink is an answer of the server for one screen of a pane.
type foundLink struct {
	at       api.PaneCell
	revision uint64
	spans    []api.LinkSpan // none if there is no address at the cell
}

func (f *foundLink) covers(at api.PaneCell, revision uint64) bool {
	if f.revision != revision || f.at.Pane != at.Pane {
		return false
	}
	return f.at == at || slices.ContainsFunc(f.spans, func(s api.LinkSpan) bool {
		return s.Row == at.Row && at.Col >= s.Start && at.Col <= s.End
	})
}

// hoverMouse follows the pointer. A terminal that does not report the release
// of Ctrl shows it with the next event.
func (m *Model) hoverMouse(ev Event) {
	m.hover.x, m.hover.y = ev.X, ev.Y
	if ev.Kind != Motion || ev.Button != None || ev.Mods&api.ModCtrl == 0 {
		m.endHover()
		return
	}
	m.hover.on, m.dirty = true, true
	m.askHover()
}

// hoverKey follows Ctrl itself, for the terminals that report it.
func (m *Model) hoverKey(k tea.Key, down bool) {
	switch {
	case k.Code == tea.KeyLeftCtrl || k.Code == tea.KeyRightCtrl:
		if !down {
			m.endHover()
		} else if !m.hover.on {
			m.hover.on, m.dirty = true, true
			m.askHover()
		}
	case down && k.Mod&tea.ModCtrl == 0:
		m.endHover()
	}
}

func (m *Model) endHover() {
	if m.hover.on {
		m.hover.on, m.dirty = false, true
	}
}

// hovered is the cell of a pane under the pointer with Ctrl held, if nothing
// lies over it.
func (m *Model) hovered() (tile, api.PaneCell, bool) {
	s, ok := m.router.at(m.hover.x, m.hover.y)
	t := m.targets[s.ID]
	if !m.hover.on || !ok || t.kind != onScreen || m.mode.kind != noMode || !m.mouseSettings().Capture {
		return tile{}, api.PaneCell{}, false
	}
	// The screen may be newer than the surface.
	current := t.tile
	if current.screen = m.client.Screen(current.id); current.screen == nil {
		return tile{}, api.PaneCell{}, false
	}
	x, y := m.hover.x-current.inner.X, m.hover.y-current.inner.Y
	if x >= int(current.screen.Cols) || y >= rows(current) {
		return tile{}, api.PaneCell{}, false
	}
	return current, cell(current, x, y), true
}

// askHover asks for an address written in the text under the pointer.
func (m *Model) askHover() {
	t, at, ok := m.hovered()
	if !ok || m.hover.asking {
		return
	}
	s := t.screen
	c := &s.Cells[at.Row*int(s.Cols)+at.Col]
	if c.Link != "" || c.Text == "" || c.Text == " " || m.hover.found.covers(at, s.Revision) || m.pathsOf(t.id).at(s, at) != nil {
		return
	}
	m.hover.asking = true
	revision := s.Revision
	m.client.Call(api.MethodPaneLink, at, func(res json.RawMessage, err error) {
		m.hover.asking = false
		var out api.Link
		if err != nil || json.Unmarshal(res, &out) != nil || browser.Check(out.URL) != nil {
			out.Spans = nil
		}
		m.hover.found, m.dirty = foundLink{at, revision, out.Spans}, true
		now := m.client.Screen(state.ID(at.Pane))
		if _, under, ok := m.hovered(); ok && now != nil && (under != at || now.Revision != revision) {
			m.askHover()
		}
	})
}

// hyperlinkSpans are the cells around index that share its hyperlink, over the
// ends of rows. The cell after a wide character belongs to it.
func hyperlinkSpans(s *proto.Screen, index int) []api.LinkSpan {
	cols := int(s.Cols)
	linkAt := func(i int) string {
		c := &s.Cells[i]
		if c.Link == "" && i%cols > 0 && s.Cells[i-1].Attrs&proto.AttrWide != 0 {
			return s.Cells[i-1].Link
		}
		return c.Link
	}
	url := linkAt(index)
	if browser.Check(url) != nil {
		return nil
	}
	start, end := index, index
	for start > 0 && linkAt(start-1) == url {
		start--
	}
	for end+1 < len(s.Cells) && linkAt(end+1) == url {
		end++
	}
	var out []api.LinkSpan
	for row := start / cols; row <= end/cols; row++ {
		out = append(out, api.LinkSpan{Row: row, Start: max(start-row*cols, 0), End: min(end-row*cols, cols-1)})
	}
	return out
}

// underlineLink marks the link under the pointer in the drawn pane.
func (m *Model) underlineLink(c *canvas, t tile) {
	under, at, ok := m.hovered()
	if !ok || under.id != t.id {
		return
	}
	s := under.screen
	index := at.Row*int(s.Cols) + at.Col
	spans := hyperlinkSpans(s, index)
	if path := m.pathsOf(t.id).at(s, at); spans == nil && path != nil {
		spans = path.Spans
	} else if spans == nil && s.Cells[index].Link == "" && m.hover.found.covers(at, s.Revision) {
		spans = m.hover.found.spans
	}
	restyle(c, t, spans, func(style *uv.Style, _ *proto.Cell) { style.Underline = cmp.Or(style.Underline, uv.UnderlineSingle) })
}
