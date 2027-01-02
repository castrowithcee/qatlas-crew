// Package overview is what a tab with the overview of a space shows: how all its repositories stand, and the agents
// running in it. It runs no git itself, the server answers for its own machine. All names and contents are untrusted.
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
	"github.com/castrowithcee/qatlas-crew/internal/ui/line"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// refreshEvery is how often the shown repositories are read again.
	refreshEvery = 5 * time.Second
	// parallel is how many repositories are read at a time, so that a slow one holds up no other.
	parallel = 4
)

// Area shows the repositories in the folder of its tab.
type Area struct {
	client *client.Client
	host   ui.Host
	prefs  Prefs
	styles tui.Styles
	after  func(time.Duration, func(time.Time) tea.Msg) tea.Cmd
	now    func() time.Time

	at      *place
	shown   bool
	beat    int // which chain of refreshes counts
	running int // requests of repositories that are open
	// counting is set while the one request for code lines is open.
	counting bool
	// measuring is set while the one request of measure is open.
	measuring bool
	width     int // of the last drawing
	height    int
	cmds      []tea.Cmd
	dragging  bool // the thumb of the scrollbar is held

	// of the last drawing
	items  []target     // what each openable thing opens
	hits   [][]hit      // the items on each line of the scrolled part
	spots  []spot       // what else can be clicked
	limits []spot       // the numbers of large files, id is what their tooltip says
	keys   []tui.Target // the actions above
	paged  bool         // the page of one repository is drawn
	drawn  string       // which
	backed bool         // and it was opened from the list
	large  bool         // the page of large files is drawn
	bodyY  int          // the line the scrolled part starts at
	bar    look.Scrollbar
}

// Prefs is what the client remembers between its runs.
type Prefs interface {
	CardsView() bool
	SetCardsView(cards bool)
}

// hit is an item in the columns from up to to of a line.
type hit struct{ from, to, item int }

// spot is a button or a title to click.
type spot struct {
	rect tui.Rect
	id   string
}

func (s spot) holds(x, y int) bool {
	return y >= s.rect.Y && y < s.rect.Y+s.rect.Height && x >= s.rect.X && x < s.rect.X+s.rect.Width
}

// target is what an item opens: a pane, or else a repository, or one of its working trees, whose folder is
// tree then.
type target struct {
	repo, tree string
	pane       state.ID
	large      bool // the large files of repo
}

// place is what the area shows.
type place struct {
	space   state.ID // or the worktree group
	tab     state.ID // whose folder the server knows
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

	// what the list shows
	query  line.Line
	typing bool // into the filter
	only   int  // of quickNames
	order  int  // of sortNames
	detail bool // the page of one of them is open
	opened string

	large *largeView // the page of large files, nil while it does not show
}

type row struct {
	data   *api.OverviewRepo
	err    string
	asking bool

	code    *api.OverviewCode
	codeErr bool
	codeFor string // the commit code and codeErr are of
	top     int    // first line shown of its page
	sel     int    // of the openable items of its page
}

type tickMsg struct{ beat int }

// New returns the area.
func New(c *client.Client, prefs Prefs) *Area {
	return &Area{client: c, prefs: prefs, styles: look.Styles(), after: tea.Tick, now: time.Now, at: &place{rows: map[string]*row{}}}
}

// Reconnect implements ui.Reconnector.
func (a *Area) Reconnect(c *client.Client) { a.client = c }

// Attach implements ui.Hosted.
func (a *Area) Attach(h ui.Host) { a.host = h }

// Update implements ui.Area.
func (a *Area) Update(msg tea.Msg) (cmd tea.Cmd, done bool) {
	switch msg := msg.(type) {
	case ui.AreaShown:
		a.show(msg)
	case ui.AreaHidden:
		a.shown = false
		a.beat++
		a.at.typing = false
	case tickMsg:
		if a.shown && msg.beat == a.beat {
			a.retryLarge()
			a.schedule()
			a.load(a.at)
		}
	case tea.KeyPressMsg:
		done = a.key(msg)
	case tea.PasteMsg:
		a.paste(msg.Content)
	case ui.ActionMsg:
		a.at.typing = false
		a.press(msg.ID)
	case actionMsg:
		a.act(msg.repo, msg.do)
	case largeMsg:
		a.largeDo(msg)
	case ui.Gesture:
		a.gesture(msg)
	}
	a.fetchLarge()
	a.measure()
	if len(a.cmds) > 0 {
		cmd, a.cmds = tea.Batch(a.cmds...), nil
	}
	return cmd, done
}

func (a *Area) paste(text string) {
	if a.Typing() {
		before := a.at.query.String()
		a.at.query.Insert(printable(text))
		a.refiltered(before)
	}
}

func (a *Area) show(msg ui.AreaShown) {
	p := a.at
	p.space, p.tab, a.shown = msg.Place, msg.Tab, true
	a.beat++
	a.schedule()
	a.retry(p)
	a.retryLarge()
	a.load(p)
	a.count()
}

// retryLarge lets the large files be asked for again where that has failed.
func (a *Area) retryLarge() {
	a.client.RetryLarge()
	if v := a.at.large; v != nil {
		v.err = ""
	}
}

// retry lets what could not be counted in full be counted once more.
func (a *Area) retry(p *place) {
	for _, r := range p.rows {
		if r.codeErr || r.code != nil && r.code.Incomplete {
			r.codeFor = ""
		}
	}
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
	ask(a, api.MethodGitRepos, api.GitReposList{Space: p.tab}, func(res api.GitRepos, err error) {
		p.listing = false
		if err != nil {
			p.err = look.Reason(err)
			return
		}
		added := slices.DeleteFunc(slices.Clone(res.Repos), func(r string) bool { return slices.Contains(p.repos, r) })
		if res.Root != p.root {
			if p.known {
				p.large, a.large = nil, false
			}
			p.rows, p.queue, added = map[string]*row{}, nil, res.Repos
			p.detail = false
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
	ask(a, api.MethodOverviewRepo, api.GitAt{Space: p.tab, Repo: repo}, func(res api.OverviewRepo, err error) {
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
		ask(a, api.MethodOverviewCode, api.GitAt{Space: p.tab, Repo: repo}, func(res api.OverviewCode, err error) {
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
