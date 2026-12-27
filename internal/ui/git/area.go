// Package git is the area that shows the repositories of a space: what has
// changed, the history and the branches. It runs no git itself, the server
// answers for its own machine. All names and contents are untrusted.
package git

import (
	"encoding/json"
	"slices"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/highlight/code"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// refreshEvery is how often the shown view asks what changed.
	refreshEvery = 1500 * time.Millisecond
	// reposEvery is how many refreshes pass before the repositories are asked for again.
	reposEvery = 8
	// probeEvery is how long the repositories of a space that shows none are not asked for again.
	probeEvery = 30 * time.Second
)

// view is one of the things the area shows of a repository.
type view interface {
	name() string
	// refresh asks what changed. It sends nothing while its last question is open.
	refresh()
	draw(g *page, focused bool)
	// actions are those above the view in width cells.
	actions(width int) []look.Action
	// way names what the way back in the head leads to in width cells, empty for none.
	way(width int) string
	// press does what an action or a button says.
	press(id string)
	// key reports that the area is done with the keyboard.
	key(msg tea.KeyPressMsg) (done bool)
	// gesture takes the mouse, with places in the area.
	gesture(g ui.Gesture)
	longPressAt(x, y int) bool
	// hoverAt is what a click at x, y would act on beside the targets and bars of the drawing.
	hoverAt(x, y int) (ui.Rect, bool)
	// choices are the entries of its menu, about what is marked.
	choices() []ui.Choice
	// more are those of the menu "More", with what the actions above have no room for.
	more() []ui.Choice
	// take gets the choices of its menus.
	take(msg tea.Msg)
	// typing reports that every key belongs to the view.
	typing() bool
}

// Area shows the repositories of a space.
type Area struct {
	ui.Selection // of text in the diff and in the commit shown
	over         selSource

	client *client.Client
	host   ui.Host
	styles tui.Styles
	syntax *code.Highlighter
	after  func(time.Duration, func(time.Time) tea.Msg) tea.Cmd
	now    func() time.Time
	zone   *time.Location // of the dates shown

	places map[state.ID]*place
	at     *place // of the space on the screen, nil before the first AreaShown
	shown  bool
	beat   int // which chain of refreshes counts
	beats  int
	cmds   []tea.Cmd // wait to start

	targets []tui.Target // of the last drawing
	drawn   int          // its width
	bars    []ui.Bar     // of the last drawing
	grip    ui.BarGrip
}

// place is what the area keeps for one space.
type place struct {
	space  state.ID
	found  bool      // there were repositories when last asked
	probed time.Time // when the repositories were last asked for
	root   string    // the folder of the space
	repos  []string  // as git.repos names them
	repo   string
	known  bool // the repositories have come
	asked  bool // and are asked for right now
	err    string
	views  []view // of repo, made anew for another one
	view   int
	wanted *string // the repository to show next, set by ShowRepo

	job      *job // covers the view while not nil
	messages map[draftKey]*message
}

type tickMsg struct{ beat int }

type repoMsg struct {
	place *place
	repo  string
}

// New returns the area of the repositories.
func New(c *client.Client) *Area {
	return &Area{client: c, styles: look.Styles(), syntax: code.New(), after: tea.Tick, now: time.Now, zone: time.Local, places: map[state.ID]*place{}}
}

// Reconnect implements ui.Reconnector.
func (a *Area) Reconnect(c *client.Client) { a.client = c }

// Title implements ui.Area.
func (a *Area) Title() string { return "Git" }

// Available implements ui.Area. A folder in no repository can still hold some:
// they are asked for in the background and the answer is kept.
func (a *Area) Available(space *state.Space) bool {
	if space == nil {
		return false
	}
	if _, ok := a.client.Git(space.ID); ok || isGroup(space) {
		return true
	}
	p := a.placeOf(space.ID)
	if !p.asked && a.now().Sub(p.probed) >= probeEvery {
		a.loadRepos(p)
	}
	return p.found
}

// isGroup reports that space stands for a worktree group, which is always a
// repository, though the client hears nothing about it.
func isGroup(space *state.Space) bool {
	return slices.ContainsFunc(space.Groups, func(g *state.Group) bool { return g.ID == space.ID })
}

// HasRepos implements ui.RepoArea.
func (a *Area) HasRepos(space *state.Space) bool { return a.Available(space) }

func (a *Area) placeOf(space state.ID) *place {
	p := a.places[space]
	if p == nil {
		p = &place{space: space}
		a.places[space] = p
	}
	return p
}

// Attach implements ui.Hosted.
func (a *Area) Attach(h ui.Host) { a.host = h }

// Update implements ui.Area.
func (a *Area) Update(msg tea.Msg) (cmd tea.Cmd, done bool) {
	switch msg := msg.(type) {
	case ui.AreaShown:
		a.show(msg.Space)
	case ui.AreaHidden:
		a.ClearSelection()
		a.shown = false
		a.beat++
	case ui.AreaSynced:
	case ui.ActionMsg:
		a.press(msg.ID, 1, 1)
	case tickMsg:
		a.tick(msg)
	case tea.KeyPressMsg:
		done = a.key(msg)
	case tea.PasteMsg:
		if c, ok := a.current().(*changes); ok && a.at.job == nil {
			c.paste(msg.Content)
		}
	case ui.Gesture:
		a.gesture(msg)
	case repoMsg:
		a.pick(msg)
	case historyMsg:
		a.showHistory(msg)
	default:
		if v := a.current(); v != nil {
			v.take(msg)
		}
	}
	if len(a.cmds) > 0 {
		cmd, a.cmds = tea.Batch(a.cmds...), nil
	}
	return cmd, done
}

// LongPressAt implements ui.LongPresser.
func (a *Area) LongPressAt(x, y int) bool {
	v := a.current()
	if v == nil || a.at.job != nil {
		return false
	}
	for _, b := range a.bars {
		if b.Shown() && x == b.X && y >= b.Y && y < b.Y+b.Height {
			return false
		}
	}
	return v.longPressAt(x, y)
}

func (a *Area) current() view {
	if a.at == nil || len(a.at.views) == 0 {
		return nil
	}
	return a.at.views[a.at.view]
}

// live reports that an answer for v is still wanted.
func (a *Area) live(p *place, v view) bool {
	return a.shown && a.at == p && slices.Contains(p.views, v)
}

func (a *Area) show(space state.ID) {
	p := a.placeOf(space)
	a.at, a.shown = p, true
	a.beat++
	a.schedule()
	a.loadRepos(p)
	if a.takeWanted(p) {
		return
	}
	a.refreshShown()
}

// refreshShown asks what changed for the shown view and, for the head, for the changes.
func (a *Area) refreshShown() {
	v := a.current()
	if v == nil {
		return
	}
	v.refresh()
	if status := a.at.views[0]; status != v {
		status.refresh()
	}
}

// ShowRepo implements ui.RepoShower.
func (a *Area) ShowRepo(space state.ID, repo string) { a.placeOf(space).wanted = &repo }

// takeWanted opens the repository ShowRepo asked for, once it is known.
func (a *Area) takeWanted(p *place) bool {
	if p.wanted == nil || p.job != nil || !slices.Contains(p.repos, *p.wanted) {
		return false
	}
	repo := *p.wanted
	p.wanted = nil
	if repo == p.repo && p.views != nil {
		return false
	}
	a.open(p, repo)
	return true
}

func (a *Area) schedule() {
	beat := a.beat
	if cmd := a.after(refreshEvery, func(time.Time) tea.Msg { return tickMsg{beat} }); cmd != nil {
		a.cmds = append(a.cmds, cmd)
	}
}

func (a *Area) tick(msg tickMsg) {
	if !a.shown || msg.beat != a.beat || a.at == nil {
		return
	}
	a.beats++
	a.schedule()
	if a.beats%reposEvery == 0 || !a.at.known {
		a.loadRepos(a.at)
	}
	if v := a.current(); v != nil {
		v.refresh()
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

func (a *Area) loadRepos(p *place) {
	if p.asked {
		return
	}
	p.asked, p.probed = true, a.now()
	ask(a, api.MethodGitRepos, api.GitReposList{Space: p.space}, func(res api.GitRepos, err error) {
		p.asked = false
		if err == nil {
			p.found = len(res.Repos) > 0
		}
		switch {
		case !a.shown || a.at != p:
		case err != nil:
			p.err = reason(err)
		default:
			a.took(p, res)
		}
	})
}

func (a *Area) took(p *place, res api.GitRepos) {
	moved := res.Root != p.root
	p.root, p.repos, p.known, p.err = res.Root, res.Repos, true, ""
	switch {
	case len(res.Repos) == 0:
		p.views = nil
	case a.takeWanted(p):
	case moved || p.views == nil || !slices.Contains(res.Repos, p.repo):
		repo := res.Repos[0]
		if slices.Contains(res.Repos, "") {
			repo = ""
		}
		a.open(p, repo)
	}
}

// open shows a repository from the start.
func (a *Area) open(p *place, repo string) {
	p.repo = repo
	p.views = []view{a.newChanges(p, repo), a.newHistory(p, repo), a.newBranches(p, repo), a.newStashes(p, repo)}
	p.view = min(p.view, len(p.views)-1)
	p.views[p.view].refresh()
	if p.view != 0 {
		p.views[0].refresh()
	}
}

func (a *Area) pick(msg repoMsg) {
	if msg.place == a.at && slices.Contains(a.at.repos, msg.repo) && msg.repo != a.at.repo {
		a.open(a.at, msg.repo)
	}
}

func (a *Area) key(msg tea.KeyPressMsg) (done bool) {
	v := a.current()
	if v == nil {
		return msg.String() == "esc"
	}
	if a.at.job != nil {
		return a.jobKey(msg)
	}
	if v.typing() {
		return v.key(msg)
	}
	if msg.String() == "r" && len(a.at.repos) > 1 {
		a.repoMenu(1, 1)
		return false
	}
	if i := slices.Index([]string{"1", "2", "3", "4"}, msg.String()); i >= 0 && i < len(a.at.views) {
		a.turn(i)
		return false
	}
	return v.key(msg)
}

// turn shows another view.
func (a *Area) turn(i int) {
	a.at.view = i
	a.refreshShown()
}

func (a *Area) gesture(g ui.Gesture) {
	if a.at == nil || a.grip.Own(a.bars, g, g.LX, g.LY) {
		return
	}
	if a.barClick(g) {
		return
	}
	if a.at.job != nil {
		a.jobGesture(g)
		return
	}
	if c, ok := a.current().(*changes); ok && c.writing != nil && a.at.job == nil {
		c.messageGesture(c.writing, g)
		return
	}
	if v := a.current(); v != nil {
		v.gesture(g)
	}
}

// barClick does what the action or button at x, y says and reports that there was one. A title is one too.
func (a *Area) barClick(g ui.Gesture) bool {
	if g.Kind != ui.Click && g.Kind != ui.DoubleClick || g.Button != ui.Left {
		return false
	}
	hit := tui.NewMouseMap(a.targets, true, nil).Hit(g.LX, g.LY)
	id, ok := look.ActionClicked(hit)
	if !ok {
		id, ok = look.Clicked(hit)
	}
	if ok {
		a.press(id, g.LX, g.LY)
	}
	return ok
}

// menu offers what can be done with what is marked in v.
func (a *Area) menu(v view, x, y int) {
	a.openMenu(v.choices(), x, y)
}

func (a *Area) openMenu(choices []ui.Choice, x, y int) {
	if len(choices) > 0 {
		for i := range choices {
			choices[i].Key = menuKey(choices[i].Msg)
		}
		a.host.OpenMenu(x, y, choices)
	}
}

func (a *Area) repoMenu(x, y int) {
	p := a.at
	choices := make([]ui.Choice, len(p.repos))
	for i, repo := range p.repos {
		label := look.RepoName(p.root, repo)
		if repo == p.repo {
			label += " (shown)"
		}
		choices[i] = ui.Choice{Label: ascii(label), Msg: repoMsg{p, repo}}
	}
	a.host.OpenMenu(x, y, choices)
}

// ascii writes a name as the labels of a menu want it.
func ascii(s string) string {
	q := strconv.QuoteToASCII(s)
	return q[1 : len(q)-1]
}
