package files

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
)

// The search of a server with files.search: the hits come while it runs. Names and texts of the hits are untrusted.

const (
	doStopFind = "files.find.stop"

	findOpen     = "find open"
	findShow     = "find show"
	findCopy     = "find copy"
	findCopyPath = "find copy path"

	// noSuchFolder is what the server says about a start folder that is not there.
	noSuchFolder = "no such file or folder"
)

// findFocus is what of the search has the keyboard, in the order of tab.
type findFocus int

const (
	onQuery findFocus = iota
	onScope
	onKind
	onRegexp
	onStart
	onHits
)

// finder is the search in place of the list.
type finder struct {
	content, machine, regexp bool
	query, start             line.Line
	applied                  string // the start folder the search is for
	focus                    findFocus
	sent                     string // the text Enter started on the whole machine
	bad                      string // why no search started
	run                      *findRun
	cursor, top              string // rows by their ids, which stay while more hits come
	height, listY, listWidth int    // of the hits as drawn last
	sel                      ui.Selection
}

// findRun is one search of the server and what it has found.
type findRun struct {
	client *client.Client
	job    string // "" while none is known
	over   bool   // its answers count no more
	paused bool   // ended while the area was away, to run again
	done   bool
	halted bool // stopped by the user
	failed string
	// invalid says that the text is no regular expression.
	invalid           bool
	since             int
	total, limit      int
	end               string
	network, skipped  []string
	unreadable, large int
	groups            []*findGroup
	byFile            map[string]*findGroup
	rows              []findRow
}

// findGroup is a name, or a file with its lines that match.
type findGroup struct {
	root, path, kind string
	lines            []api.FileSearchHit
}

// findRow is a row of the hits: line is -1 for the one of the name.
type findRow struct {
	group *findGroup
	line  int
}

func (r findRow) id() string {
	id := r.group.root + "\x00" + r.group.path
	if r.line >= 0 {
		id += "\x00" + strconv.FormatInt(r.group.lines[r.line].Line, 10)
	}
	return id
}

type findMsg struct {
	f    *finder
	what string
	row  string
}

// searches reports that the server can search in the background.
func (a *Area) searches() bool { return a.client.Can(proto.CapFilesSearch) }

// openFinder shows the search in place of the list, starting in the shown folder.
func (a *Area) openFinder(p *place, content bool) {
	a.closeFind(p)
	start := ""
	if p.root != "" {
		start = a.fullOf(api.FilesAt{Root: p.root, Path: keyOf(p.dir())})
	}
	p.finder = &finder{content: content, start: line.New(start), applied: start}
}

// closeFind ends the search and goes back to the list.
func (a *Area) closeFind(p *place) {
	if p.finder != nil {
		a.endRun(p.finder.run)
		p.finder = nil
	}
}

// endRun ends a search, also on the server.
func (a *Area) endRun(r *findRun) {
	if r == nil || r.over {
		return
	}
	r.over = true
	if r.job != "" {
		r.client.Send(api.MethodFilesSearchEnd, api.FileSearchRef{Job: r.job})
	}
}

// pauseFind ends a search that goes on while the area is not on the screen.
func (a *Area) pauseFind() {
	if f := a.at.finder; f != nil && f.run != nil && !f.run.done && !f.run.over {
		a.endRun(f.run)
		f.run.paused = true
		f.sel.ClearSelection()
	}
}

// resumeFind searches again what pauseFind ended, or what another connection was lost for.
func (a *Area) resumeFind(p *place) {
	f := p.finder
	if f == nil || f.run == nil {
		return
	}
	if f.run.paused || f.run.client != a.client && (!f.run.done || f.run.failed != "") {
		a.refind(p)
	}
}

// waits reports that only Enter starts the search, as it takes long.
func (f *finder) waits() bool { return f.content && f.machine && f.sent != f.query.String() }

// refind ends the search and starts the one for what the fields say now.
func (a *Area) refind(p *place) {
	f := p.finder
	a.endRun(f.run)
	f.sel.ClearSelection()
	if f.run == nil || !f.run.paused { // a paused search finds the marked row again
		f.cursor, f.top = "", ""
	}
	f.run, f.bad = nil, ""
	f.applied = f.start.String()
	if f.query.String() == "" || f.waits() {
		return
	}
	if f.machine {
		a.startRun(p, "")
		return
	}
	if strings.HasPrefix(f.applied, "~") && a.home == "" {
		a.findHome(p, f)
		return
	}
	path, ok := a.parsePath(f.applied, a.home)
	if !ok || a.windows() && path.top == api.DirDrives {
		f.bad = f.applied + " is no folder"
		return
	}
	a.startRun(p, a.upTo(path, len(path.names)))
}

// findHome learns the home folder, which ~ stands for, and then searches.
func (a *Area) findHome(p *place, f *finder) {
	direct(a, api.MethodDirList, api.DirList{}, func(res api.Dirs, err error) {
		if p.finder != f || f.run != nil {
			return
		}
		if err != nil || res.Path == "" {
			f.bad = "The home folder is not known"
			return
		}
		a.home = res.Path
		a.refind(p)
	})
}

func (a *Area) startRun(p *place, root string) {
	f := p.finder
	r := &findRun{client: a.client, byFile: map[string]*findGroup{}}
	f.run = r
	req := api.FileSearchStart{FilesAt: api.FilesAt{Space: p.tab, Root: root}, Machine: f.machine, Content: f.content,
		Regexp: f.regexp, Query: f.query.String(), Search: a.name, Hidden: a.switches().ShowHidden}
	direct(a, api.MethodFilesSearchStart, req, func(res api.FileSearchStarted, err error) {
		switch {
		case r.over: // left meanwhile
			if err == nil {
				r.client.Send(api.MethodFilesSearchEnd, api.FileSearchRef{Job: res.Job})
			}
		case err != nil:
			r.done, r.failed, r.invalid = true, reason(err), codeOf(err) == api.CodeExpression
		default:
			r.job = res.Job
			a.readFind(r)
		}
	})
}

// readFind asks for the hits again and again until the search is done. The server paces the answers.
func (a *Area) readFind(r *findRun) {
	req := api.FileSearchRead{FileSearchRef: api.FileSearchRef{Job: r.job}, Since: r.since}
	ask(a, api.MethodFilesSearchRead, req, func(res api.FileSearch, err error) {
		switch {
		case r.over:
		case err != nil:
			r.done, r.failed = true, reason(err)
			if codeOf(err) == api.CodeNotFound {
				r.failed = "the search was stopped"
			}
		default:
			a.takeHits(r, res)
			if !res.Done {
				a.readFind(r)
				return
			}
			a.endRun(r) // the server may forget it
		}
	})
}

// take adds the hits of an answer and what it says about the search.
func (r *findRun) take(res api.FileSearch) {
	r.since = res.Next
	r.total, r.end, r.limit, r.network, r.skipped = res.Total, res.End, res.Limit, res.Network, res.Skipped
	r.unreadable, r.large, r.done = res.Unreadable, res.Large, res.Done
	if res.Failed {
		r.done, r.failed = true, res.Reason
	}
	for _, h := range res.Hits {
		key := h.Root + "\x00" + h.Path
		g := r.byFile[key]
		if g == nil {
			g = &findGroup{root: h.Root, path: h.Path, kind: h.Kind}
			r.byFile[key], r.groups = g, append(r.groups, g)
		}
		if h.Line > 0 {
			g.lines = append(g.lines, h)
		}
	}
	r.rows = r.rows[:0]
	for _, g := range r.groups {
		for i := -1; i < len(g.lines); i++ {
			r.rows = append(r.rows, findRow{g, i})
		}
	}
}

func (f *finder) rows() []findRow {
	if f.run == nil {
		return nil
	}
	return f.run.rows
}

// rowOf is the place of the row with id, -1 if it is not there.
func (f *finder) rowOf(id string) int {
	if id == "" {
		return -1
	}
	return slices.IndexFunc(f.rows(), func(r findRow) bool { return r.id() == id })
}

// marked is the row with the mark, the first one while none was chosen.
func (f *finder) markedRow() int { return max(f.rowOf(f.cursor), 0) }

func (f *finder) first() int {
	return max(min(f.rowOf(f.top), len(f.rows())-f.height), 0)
}

// scrollTo shows the rows from row i on.
func (f *finder) scrollTo(i int) {
	rows := f.rows()
	if i = max(min(i, len(rows)-f.height), 0); len(rows) > 0 {
		f.top = rows[i].id()
	}
}

// markRow marks row i and brings it into sight.
func (f *finder) markRow(i int) {
	rows := f.rows()
	if len(rows) == 0 {
		return
	}
	i = max(min(i, len(rows)-1), 0)
	f.cursor = rows[i].id()
	switch first := f.first(); {
	case i < first:
		f.scrollTo(i)
	case i >= first+f.height:
		f.scrollTo(i - f.height + 1)
	}
}

// foundPath is the whole path of a hit, or of the folder it is in.
func (a *Area) foundPath(g *findGroup, folder bool) string {
	path := g.path
	if folder {
		path = parentKey(path)
	}
	return a.fullOf(api.FilesAt{Root: g.root, Path: path})
}

// openHit opens the file of row i, at its line, or shows the folder.
func (a *Area) openHit(p *place, i int) {
	f := p.finder
	rows := f.rows()
	if i < 0 || i >= len(rows) {
		return
	}
	g, n := rows[i].group, rows[i].line
	if g.kind == api.FileKindDir {
		a.showHit(p, g, true)
		return
	}
	var spot ui.FileSpot
	if len(g.lines) > 0 {
		spot.Line = int(g.lines[max(n, 0)].Line)
		if !f.regexp {
			spot.Query = f.query.String()
		}
	}
	a.openFile(g.root, g.path, spot)
}

// showHit goes to the folder of a hit and marks it there, or into it if it is a folder to open.
func (a *Area) showHit(p *place, g *findGroup, into bool) {
	folder, name := parentKey(g.path), g.path[strings.LastIndexByte(g.path, '/')+1:]
	if into {
		folder, name = g.path, ""
	}
	full := a.fullOf(api.FilesAt{Root: g.root, Path: folder})
	root, dir := g.root, partsOf(folder)
	if rel, ok := a.below(p.root, full); ok {
		root, dir = p.outside, rel
	}
	a.closeFind(p)
	a.goTo(p, root, dir)
	if name != "" {
		p.markOnce(entryPath(dir, name))
	}
}

// below is the way from the folder root to the folder full, if that is not outside of it.
func (a *Area) below(root, full string) ([]string, bool) {
	from, ok := a.parsePath(root, a.home)
	to, ok2 := a.parsePath(full, a.home)
	if !ok || !ok2 || from.top != to.top || len(to.names) < len(from.names) || !slices.Equal(from.names, to.names[:len(from.names)]) {
		return nil, false
	}
	return to.names[len(from.names):], true
}

// foundChosen does what an entry of the menu of a hit asks.
func (a *Area) foundChosen(msg findMsg) error {
	p := a.at
	if p.finder != msg.f {
		return nil
	}
	i := msg.f.rowOf(msg.row)
	if i < 0 {
		return errors.New("the hit is gone")
	}
	g := msg.f.rows()[i].group
	at := api.FilesAt{Root: g.root, Path: g.path}
	switch msg.what {
	case findOpen:
		a.openHit(p, i)
	case findShow:
		a.showHit(p, g, false)
	case findCopy:
		a.host.CopyFiles([]api.FilesAt{at})
	case findCopyPath:
		a.host.CopyPaths([]api.FilesAt{at})
	}
	return nil
}

// stopFind ends the search and keeps what it has found.
func (a *Area) stopFind(p *place) {
	if f := p.finder; f != nil && f.run != nil && !f.run.done {
		a.endRun(f.run)
		f.run.done, f.run.halted = true, true
	}
}
