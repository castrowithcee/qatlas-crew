// Package overview is the area that shows how all repositories of a space stand, and the agents running in it. It
// runs no git itself, the server answers for its own machine. All names and contents are untrusted.
package overview

import (
	"encoding/json"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// refreshEvery is how often the shown repositories are read again.
	refreshEvery = 5 * time.Second
	// parallel is how many repositories are read at a time, so that a slow one holds up no other.
	parallel = 4
)

// Area shows the repositories of a space.
type Area struct {
	client *client.Client
	repos  ui.RepoArea // says whether a space has repositories at all
	host   ui.Host
	styles tui.Styles
	after  func(time.Duration, func(time.Time) tea.Msg) tea.Cmd
	now    func() time.Time

	places  map[state.ID]*place
	at      *place // of the space on the screen, nil before the first AreaShown
	shown   bool
	beat    int // which chain of refreshes counts
	running int // requests of repositories that are open
	// counting is set while the one request for code lines is open.
	counting bool
	width    int // of the last drawing
	cmds     []tea.Cmd
	dragging bool // the thumb of the scrollbar is held

	// of the last drawing
	owners  []int // the item on each line, -1 for none
	items   []target
	paged   bool   // the page of one repository is drawn
	drawn   string // which
	clickW  int    // the columns that open an item
	bar     look.Scrollbar
	buttons []tui.Target
}

// target is what an item opens: a pane, or else a repository. tree is the
// folder of the worktree the item stands for, empty for others.
type target struct {
	repo, tree string
	pane       state.ID
}

// place is what the area keeps for one space.
type place struct {
	space   state.ID
	root    string
	repos   []string
	known   bool // the repositories have come
	listing bool // and are asked for right now
	err     string
	rows    map[string]*row
	queue   []string // of the rows still to read
	sel     int      // of the openable items
	top     int      // first line shown
	reveal  bool     // the selection moved, scroll to it
}

type row struct {
	data   *api.OverviewRepo
	err    string
	asking bool

	code    *api.OverviewCode
	codeErr bool
	codeFor string // the commit code and codeErr are of
	top     int    // first line shown of its page
}

type tickMsg struct{ beat int }

// New returns the area. repos tells it for which spaces it has something to show.
func New(c *client.Client, repos ui.RepoArea) *Area {
	return &Area{client: c, repos: repos, styles: look.Styles(), after: tea.Tick, now: time.Now, places: map[state.ID]*place{}}
}

// Title implements ui.Area.
func (a *Area) Title() string { return "Overview" }

// Available implements ui.Area.
func (a *Area) Available(space *state.Space) bool { return space != nil && a.repos.HasRepos(space) }

// Attach implements ui.Hosted.
func (a *Area) Attach(h ui.Host) { a.host = h }

// Update implements ui.Area.
func (a *Area) Update(msg tea.Msg) (cmd tea.Cmd, done bool) {
	switch msg := msg.(type) {
	case ui.AreaShown:
		a.show(msg.Space)
	case ui.AreaHidden:
		a.shown = false
		a.beat++
	case tickMsg:
		if a.shown && msg.beat == a.beat {
			a.schedule()
			a.load(a.at)
		}
	case tea.KeyPressMsg:
		done = a.key(msg.String())
	case actionMsg:
		a.act(msg.space, msg.repo, msg.do)
	case ui.Gesture:
		a.gesture(msg)
	}
	if len(a.cmds) > 0 {
		cmd, a.cmds = tea.Batch(a.cmds...), nil
	}
	return cmd, done
}

func (a *Area) show(space state.ID) {
	p := a.places[space]
	if p == nil {
		p = &place{space: space, rows: map[string]*row{}}
		a.places[space] = p
	}
	a.at, a.shown = p, true
	a.beat++
	a.schedule()
	for _, r := range p.rows { // what could not be counted in full is tried once more
		if r.codeErr || r.code != nil && r.code.Incomplete {
			r.codeFor = ""
		}
	}
	a.load(p)
	a.count()
}

func (a *Area) schedule() {
	beat := a.beat
	if cmd := a.after(refreshEvery, func(time.Time) tea.Msg { return tickMsg{beat} }); cmd != nil {
		a.cmds = append(a.cmds, cmd)
	}
}

// ask sends a request and decodes its answer.
func ask[T any](a *Area, method string, params any, done func(T, error)) {
	a.client.Call(method, params, func(res json.RawMessage, err error) {
		var out T
		if err == nil {
			err = json.Unmarshal(res, &out)
		}
		done(out, err)
	})
}

// load asks for the repositories of p and queues all it knows of.
func (a *Area) load(p *place) {
	a.enqueue(p, p.repos)
	if p.listing {
		return
	}
	p.listing = true
	ask(a, api.MethodGitRepos, api.GitReposList{Space: p.space}, func(res api.GitRepos, err error) {
		p.listing = false
		if err != nil {
			p.err = look.Reason(err)
			return
		}
		added := slices.DeleteFunc(slices.Clone(res.Repos), func(r string) bool { return slices.Contains(p.repos, r) })
		if res.Root != p.root {
			p.rows, p.queue, added = map[string]*row{}, nil, res.Repos
		}
		p.root, p.repos, p.known, p.err = res.Root, res.Repos, true, ""
		a.enqueue(p, added)
	})
}

// enqueue reads repos, unless the area is not on the screen.
func (a *Area) enqueue(p *place, repos []string) {
	for _, repo := range repos {
		if !slices.Contains(p.queue, repo) {
			p.queue = append(p.queue, repo)
		}
	}
	a.pump()
}

// pump starts reading queued repositories while there is room and somebody sees them.
func (a *Area) pump() {
	for a.shown && a.running < parallel && len(a.at.queue) > 0 {
		p, repo := a.at, a.at.queue[0]
		p.queue = p.queue[1:]
		r := p.rows[repo]
		if r == nil {
			r = &row{}
			p.rows[repo] = r
		}
		if !r.asking {
			a.read(p, repo, r)
		}
	}
}

func (a *Area) read(p *place, repo string, r *row) {
	r.asking = true
	a.running++
	ask(a, api.MethodOverviewRepo, api.GitAt{Space: p.space, Repo: repo}, func(res api.OverviewRepo, err error) {
		r.asking = false
		a.running--
		if err != nil {
			r.data, r.err = nil, look.Reason(err)
		} else {
			r.data, r.err = &res, ""
		}
		a.pump()
		a.count()
	})
}

// head is the commit checked out in the repository of r, empty while it is not known or has none.
func (r *row) head() string {
	if r == nil || r.data == nil || len(r.data.Recent) == 0 {
		return ""
	}
	return r.data.Recent[0].ID
}

// count asks for the code lines of one repository whose commit has changed. The server answers when it is done, so
// nothing is asked twice.
func (a *Area) count() {
	if !a.shown || a.counting {
		return
	}
	p := a.at
	for _, repo := range p.repos {
		r := p.rows[repo]
		head := r.head()
		if head == "" || r.codeFor == head {
			continue
		}
		a.counting = true
		ask(a, api.MethodOverviewCode, api.GitAt{Space: p.space, Repo: repo}, func(res api.OverviewCode, err error) {
			a.counting = false
			r.codeFor, r.codeErr = head, err != nil
			if r.code = &res; err != nil {
				r.code = nil
			}
			a.count()
		})
		return
	}
}

func (a *Area) key(key string) (done bool) {
	p := a.at
	if p == nil {
		return key == "esc"
	}
	switch key {
	case "esc":
		return true
	case "up", "k":
		a.choose(p.sel-1, -1)
	case "down", "j":
		a.choose(p.sel+1, 1)
	case "home":
		a.choose(0, -1<<30)
	case "end":
		a.choose(len(a.items), 1<<30)
	case "pgup":
		*a.top() -= 10
	case "pgdown":
		*a.top() += 10
	case "enter":
		a.open(p.sel)
	default:
		if a.paged {
			for _, b := range actions {
				if b.key == key {
					a.act(p.space, a.drawn, b.id)
				}
			}
		}
	}
	return false
}

// top is the scroll position of what is drawn.
func (a *Area) top() *int {
	if a.paged {
		return &a.rowOf(a.at, a.drawn).top
	}
	return &a.at.top
}

// choose selects item i. Where the selection cannot move, a page scrolls by scroll lines instead.
func (a *Area) choose(i, scroll int) {
	i = max(min(i, len(a.items)-1), 0)
	if a.paged && (i == a.at.sel || len(a.items) == 0) {
		*a.top() += scroll
		return
	}
	a.at.sel, a.at.reveal = i, true
}

func (a *Area) gesture(g ui.Gesture) {
	switch {
	case a.at == nil:
	case g.Kind == ui.WheelStep:
		*a.top() += g.Steps * tui.WheelTextLines
	case g.Kind == ui.DragStart:
		a.dragging = a.paged && a.onBar(g.LX-(g.X-g.StartX))
		a.drag(g.LY)
	case g.Kind == ui.DragMove || g.Kind == ui.DragEnd:
		a.drag(g.LY)
		a.dragging = a.dragging && g.Kind == ui.DragMove
	case g.Kind == ui.DragCancel:
		a.dragging = false
	case (g.Kind == ui.Click || g.Kind == ui.DoubleClick) && g.Button == ui.Left:
		a.click(g)
	case g.Kind == ui.LongPress || g.Kind == ui.Click && g.Button == ui.Right:
		a.menuAt(g.LX, g.LY)
	}
}

// itemAt is the item drawn at a place.
func (a *Area) itemAt(x, y int) (int, bool) {
	if y < 0 || y >= len(a.owners) || a.owners[y] < 0 || a.owners[y] >= len(a.items) || a.paged && x >= a.clickW {
		return 0, false
	}
	return a.owners[y], true
}

// LongPressAt implements ui.LongPresser.
func (a *Area) LongPressAt(x, y int) bool {
	if a.paged {
		return y < a.bar.Height && !a.onBar(x) // the rest are buttons
	}
	_, ok := a.itemAt(x, y)
	return ok
}

// menuAt opens the menu of the repository or worktree at a place, on the page
// of a repository else that of the page.
func (a *Area) menuAt(x, y int) {
	i, ok := a.itemAt(x, y)
	if ok {
		a.at.sel = i
	}
	switch {
	case ok && a.items[i].tree != "":
		a.host.OpenMenu(x, y, a.host.PathChoices(api.FilesAt{Space: a.at.space, Root: a.items[i].tree}))
	case a.paged:
		a.menu(x, y)
	case ok && a.items[i].pane == "":
		a.host.OpenMenu(x, y, a.host.PathChoices(api.FilesAt{Space: a.at.space, Path: a.items[i].repo}))
	}
}

func (a *Area) onBar(x int) bool { return a.bar.Shown() && x == a.width-1 }

func (a *Area) drag(y int) {
	if a.dragging && a.paged {
		*a.top() = a.bar.TopAt(y)
	}
}

func (a *Area) click(g ui.Gesture) {
	if a.paged {
		for _, t := range a.buttons {
			if g.LY == t.Rect.Y && g.LX >= t.Rect.X && g.LX < t.Rect.X+t.Rect.Width {
				if id, ok := look.Clicked(tui.MouseResult{Item: t.Item}); ok && g.Kind == ui.Click {
					a.act(a.at.space, a.drawn, id) // once, a double click would do it twice
				}
				return
			}
		}
		if a.onBar(g.LX) && g.LY < a.bar.Height {
			*a.top() = a.bar.TopAt(g.LY)
			return
		}
	}
	if i, ok := a.itemAt(g.LX, g.LY); ok {
		a.at.sel = i
		a.open(i)
	}
}

// open shows what item i names: the pane of an agent, or a repository in the area of repositories.
func (a *Area) open(i int) {
	switch {
	case i < 0 || i >= len(a.items):
	case a.items[i].pane != "":
		a.host.FocusPane(a.items[i].pane)
	default:
		a.host.OpenRepo(a.at.space, a.items[i].repo)
	}
}
