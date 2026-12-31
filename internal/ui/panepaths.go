package ui

import (
	"maps"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// The files and folders that the screens of the panes name. The server finds them for a screen that may be older or
// newer than the one that shows, so a path counts only where its cells still hold the same text.

const (
	// pathsRest is how long a screen has to stay the same before the server is asked.
	pathsRest = 150 * time.Millisecond
	// pathsMost is how long it is waited for that where most of the screen stays the same, since a program that works may
	// never rest.
	pathsMost = time.Second
	// pathsTries is how often one screen is asked about while some paths may be missing.
	pathsTries = 3
)

// pathWatch holds what is known of the panes of the client turn.
type pathWatch struct {
	turn    int
	panes   map[state.ID]*panePaths
	ticking bool
	// left says that the terminal around opens links itself, see leavesLinks.
	left bool
	menu bool // one is about to open, see screenMenu
}

type panePaths struct {
	seen    uint64        // the revision of the last screen
	changed time.Time     // when it came
	since   time.Time     // the first change that was not asked about, zero for none
	tries   int           // about the last screen
	before  *proto.Screen // while it changes, the one pathsRest ago

	asked   *proto.Screen // the screen when the server was asked, nil while it is not
	askedAt time.Time
	answer  *api.PanePaths // for a screen that is still to come
	then    []func()       // wait for the answer

	known  []knownPath
	fits   []*knownPath // those of the screen fitsAt
	fitsAt uint64
}

// knownPath is a path with the text it was found in.
type knownPath struct {
	api.PanePath
	cols  uint16
	cells []knownCell
}

type knownCell struct {
	index      int
	text, link string
}

// know takes the text of a path and of the cells beside it, which would make it another one. ok is false for cells
// outside of the screen.
func know(p api.PanePath, s *proto.Screen) (k knownPath, ok bool) {
	k = knownPath{PanePath: p, cols: s.Cols}
	cols := int(s.Cols)
	for _, span := range p.Spans {
		if span.Row < 0 || span.Row >= int(s.Rows) || span.Start < 0 || span.Start > span.End || span.End >= cols {
			return k, false
		}
		for col := max(span.Start-1, 0); col <= min(span.End+1, cols-1); col++ {
			at := span.Row*cols + col
			k.cells = append(k.cells, knownCell{at, s.Cells[at].Text, s.Cells[at].Link})
		}
	}
	return k, len(k.cells) > 0
}

func (k *knownPath) fits(s *proto.Screen) bool {
	return k.cols == s.Cols && !slices.ContainsFunc(k.cells, func(c knownCell) bool {
		return c.index >= len(s.Cells) || s.Cells[c.index].Text != c.text || s.Cells[c.index].Link != c.link
	})
}

func (k *knownPath) covers(at api.PaneCell) bool {
	return slices.ContainsFunc(k.Spans, func(s api.LinkSpan) bool {
		return s.Row == at.Row && at.Col >= s.Start && at.Col <= s.End
	})
}

// on are the known paths of the screen that shows.
func (p *panePaths) on(s *proto.Screen) []*knownPath {
	if p.fitsAt == s.Revision {
		return p.fits
	}
	p.fits, p.fitsAt = nil, s.Revision
	for i := range p.known {
		if p.known[i].fits(s) {
			p.fits = append(p.fits, &p.known[i])
		}
	}
	return p.fits
}

// at is the known path at a cell of a screen, nil for none.
func (p *panePaths) at(s *proto.Screen, at api.PaneCell) *api.PanePath {
	for i := range p.known {
		if k := &p.known[i]; k.covers(at) && k.fits(s) {
			return &k.PanePath
		}
	}
	return nil
}

// findsPaths reports that paths in the terminals can be opened.
func (m *Model) findsPaths() bool {
	return m.client.Can(proto.CapPanePaths) && m.mouseSettings().Capture
}

func (m *Model) pathsOf(id state.ID) *panePaths {
	w := &m.paths
	if w.turn != m.client.turn || w.panes == nil {
		w.turn, w.panes = m.client.turn, map[state.ID]*panePaths{}
	}
	p := w.panes[id]
	if p == nil {
		p = &panePaths{}
		w.panes[id] = p
	}
	return p
}

// watchPaths notes whether the screen of a pane has changed, which has the server asked once it rests.
func (m *Model) watchPaths(t tile) {
	if t.screen == nil || !m.findsPaths() {
		return
	}
	p := m.pathsOf(t.id)
	if t.screen.Revision == p.seen {
		return
	}
	now := m.now()
	p.seen, p.changed, p.tries = t.screen.Revision, now, 0
	if p.since.IsZero() {
		p.since = now
	}
	m.takePaths(t.id, p)
	m.waitForRest()
}

type pathsMsg struct{}

func (m *Model) waitForRest() {
	if !m.paths.ticking {
		m.paths.ticking = true
		m.later = append(m.later, m.after(pathsRest, func(time.Time) tea.Msg { return pathsMsg{} }))
	}
}

func (pathsMsg) fire(m *Model) {
	m.paths.ticking = false
	if !m.findsPaths() {
		return
	}
	now := m.now()
	for id, p := range m.paths.panes {
		if p.answer != nil {
			if now.Sub(p.askedAt) >= pathsMost {
				p.answer.Revision = 0 // its screen does not come, as for a pane out of sight
			}
			m.takePaths(id, p)
		}
	}
	maps.DeleteFunc(m.paths.panes, func(id state.ID, _ *panePaths) bool { _, t := m.client.Home(id); return t == nil })
	for _, t := range m.tiles(m.layout()) {
		p := m.pathsOf(t.id)
		switch {
		case t.screen == nil || p.since.IsZero() || p.asked != nil: // the answer goes on with it
		case now.Sub(p.changed) >= pathsRest || now.Sub(p.since) >= pathsMost && mostlySame(p.before, t.screen):
			p.before = nil
			m.askPaths(t.id, func() {})
		default:
			p.before = still(t.screen)
			m.waitForRest()
		}
	}
}

// mostlySame reports that at most half of the rows with text have changed. Output that runs through has changed them all.
func mostlySame(before, now *proto.Screen) bool {
	if before == nil || before.Cols != now.Cols || before.Rows != now.Rows {
		return false
	}
	same, changed := 0, 0
	for cols, from := int(now.Cols), 0; from < len(now.Cells); from += cols {
		row := now.Cells[from : from+cols]
		switch {
		case !slices.Equal(before.Cells[from:from+cols], row):
			changed++
		case slices.ContainsFunc(row, func(c proto.Cell) bool { return c.Text != "" }):
			same++
		}
	}
	return same >= changed
}

// askPaths asks for the paths of a pane, unless that is under way, and then runs then.
func (m *Model) askPaths(id state.ID, then func()) {
	p, s := m.pathsOf(id), m.client.Screen(id)
	p.then = append(p.then, then)
	if p.asked != nil || s == nil { // each caller has a screen
		return
	}
	p.asked, p.askedAt, p.since = still(s), m.now(), time.Time{}
	m.client.Call(api.MethodPanePaths, api.Target{ID: id}, decoded(func(out api.PanePaths, err error) {
		if p.answer = &out; err != nil {
			*p.answer = api.PanePaths{Revision: p.asked.Revision}
		}
		m.takePaths(id, p)
	}))
}

// still is a screen that later output does not change.
func still(s *proto.Screen) *proto.Screen {
	out := *s
	out.Cells = slices.Clone(s.Cells)
	return &out
}

// takePaths puts an answer in use once its screen has come. One for a screen that was skipped here is of no use, so the
// server is asked again.
func (m *Model) takePaths(id state.ID, p *panePaths) {
	out, now := p.answer, m.client.Screen(id)
	if out == nil {
		return
	}
	if now != nil && out.Revision > max(now.Revision, p.asked.Revision) {
		m.waitForRest()
		return
	}
	of := p.asked
	if now != nil && out.Revision == now.Revision {
		of = now
	}
	skipped := out.Revision != of.Revision
	if !skipped {
		p.know(*out, of)
		m.dirty = true
	}
	p.asked, p.answer = nil, nil
	if (skipped || out.Partial) && p.since.IsZero() && p.tries < pathsTries {
		p.tries++
		p.since, p.changed = m.now(), m.now()
	}
	if !p.since.IsZero() {
		m.waitForRest()
	}
	then := p.then
	p.then = nil
	for _, fn := range then {
		fn()
	}
}

func (p *panePaths) know(out api.PanePaths, of *proto.Screen) {
	var known []knownPath
	for _, path := range out.Paths {
		if k, ok := know(path, of); ok {
			known = append(known, k)
		}
	}
	if out.Partial { // what was found before may be missing now
		for _, k := range p.known {
			if k.fits(of) && !slices.ContainsFunc(known, func(n knownPath) bool { return n.Path == k.Path && slices.Equal(n.Spans, k.Spans) }) {
				known = append(known, k)
			}
		}
	}
	p.known, p.fits, p.fitsAt = known, nil, 0
}

// findPath tells done the path at a cell of a screen as it was, nil for none.
func (m *Model) findPath(was *proto.Screen, at api.PaneCell, done func(*api.PanePath)) {
	id, c := state.ID(at.Pane), &was.Cells[at.Row*int(was.Cols)+at.Col]
	if !m.findsPaths() {
		done(nil)
		return
	}
	p := m.pathsOf(id)
	if path := p.at(was, at); path != nil || m.client.Screen(id) == nil || strings.TrimSpace(c.Text) == "" && c.Link == "" {
		done(path)
		return
	}
	before := p.asked != nil
	m.askPaths(id, func() {
		if before && p.at(was, at) == nil && m.client.Screen(id) != nil { // that was about an older screen
			m.askPaths(id, func() { done(p.at(was, at)) })
			return
		}
		done(p.at(was, at))
	})
}
