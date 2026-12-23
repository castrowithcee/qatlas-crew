package overview

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	uigit "github.com/castrowithcee/qatlas-crew/internal/ui/git"
)

const deadline = 30 * time.Second

var now = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

// fake is the imitated server.
type fake struct {
	mu     sync.Mutex
	repos  []string
	byName map[string]api.OverviewRepo
	silent map[string]bool
	gate   chan struct{} // holds the answers of repositories back until closed
	code   map[string]api.OverviewCode
}

func (d *fake) list(json.RawMessage) (any, string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return api.GitRepos{Root: "/work/demo", Repos: d.repos}, ""
}

func (d *fake) repo(raw json.RawMessage) (any, string) {
	var p api.GitAt
	_ = json.Unmarshal(raw, &p)
	if d.gate != nil {
		<-d.gate
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.silent[p.Repo] {
		return clienttest.Silent, ""
	}
	r, ok := d.byName[p.Repo]
	if !ok {
		return "not a repository", api.CodeInvalid
	}
	return r, ""
}

// lines answers for the code of a repository, and with silent not at all.
func (d *fake) lines(raw json.RawMessage) (any, string) {
	var p api.GitAt
	_ = json.Unmarshal(raw, &p)
	d.mu.Lock()
	defer d.mu.Unlock()
	c, ok := d.code[p.Repo]
	if !ok {
		return clienttest.Silent, ""
	}
	return c, ""
}

func simple(branch string) api.OverviewRepo {
	return api.OverviewRepo{Tree: api.OverviewTree{Branch: branch}, Commits: 1, Branches: 1}
}

func demo() *fake {
	ops := api.OverviewRepo{
		Tree:    api.OverviewTree{Branch: "main", Upstream: "origin/main", Ahead: 1, Behind: 2, Changes: 3},
		Commits: 12, Branches: 2,
		Recent: []api.GitCommit{{ID: "1234567890", Subject: "Add a thing\u202e\x1b[31m", When: now.AddDate(0, 0, -3).UnixMilli()}},
		Worktrees: []api.OverviewWorktree{
			{Path: "/work/demo/tree", Inside: true, Repo: "tree", Tree: api.OverviewTree{Branch: "feature"}},
			{Path: "/elsewhere/far", Tree: api.OverviewTree{Branch: "fix", Upstream: "origin/fix"}},
		},
	}
	code := simple("trunk")
	code.Tree = api.OverviewTree{Branch: "trunk", Unborn: true}
	code.Commits, code.Branches = 0, 0
	tree := simple("feature")
	tree.Linked = true
	tree.Recent = []api.GitCommit{{ID: "abcdef0", Subject: "Grow", When: now.UnixMilli()}}
	ops.Path = "/work/demo"
	ops.Weeks = []int{0, 1, 0, 2, 1, 1, 0, 1, 2, 1, 1, 1}
	lines := api.OverviewCode{Commit: "1234567890", Lines: 12345, Incomplete: true, Languages: []api.OverviewLanguage{
		{Name: "Go", Lines: 10000}, {Name: "Shell", Lines: 1500}, {Name: "YAML", Lines: 800}, {Name: "CSS", Lines: 45}}}
	return &fake{repos: []string{"", "code", "broken", "tree"},
		byName: map[string]api.OverviewRepo{"": ops, "code": code, "tree": tree},
		code:   map[string]api.OverviewCode{"": lines}}
}

type fixture struct {
	t      *testing.T
	server *clienttest.Server
	client *client.Client
	model  *ui.Model
	area   *Area
}

func start(t *testing.T, width, height int, d *fake) *fixture {
	t.Helper()
	server, conn := clienttest.Start(t, func(s *state.Session) { s.NewSpace("demo", "") })
	server.Answer(api.MethodGitRepos, d.list)
	server.Answer(api.MethodOverviewRepo, d.repo)
	server.Answer(api.MethodOverviewCode, d.lines)
	server.Answer(api.MethodGitStatus, func(json.RawMessage) (any, string) { return api.GitStatus{Revision: "1", Branch: "main"}, "" })
	side := &ui.Sidebar{}
	room := ui.PaneRoom(width, height, side)
	c, err := client.Attach(conn, room, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	repos := uigit.New(c)
	area := New(c, repos)
	area.after = func(time.Duration, func(time.Time) tea.Msg) tea.Cmd { return nil }
	area.now = func() time.Time { return now }
	f := &fixture{t: t, server: server, client: c, area: area}
	f.model = ui.NewModel(c, room, side, area, repos)
	f.send(tea.WindowSizeMsg{Width: width, Height: height})
	f.sync()
	sp, _ := c.Tab()
	server.SetGit(sp.ID, api.Git{Branch: "main"})
	f.wait("the repository", func() bool { return repos.Available(sp) })
	return f
}

// send drops the commands, which here only wait for the next refresh.
func (f *fixture) send(msgs ...tea.Msg) {
	for _, m := range msgs {
		f.model.Update(m)
	}
}

// sync waits until everything sent so far is answered.
func (f *fixture) sync() {
	f.t.Helper()
	for range 3 {
		answered := false
		f.client.Call(api.MethodStateGet, nil, func(json.RawMessage, error) { answered = true })
		f.wait("the answers", func() bool { return answered })
	}
}

func (f *fixture) wait(what string, cond func() bool) {
	f.t.Helper()
	testutil.WaitFor(f.t, deadline, what, func() bool {
		f.send(ui.Wake())
		return cond()
	})
}

func (f *fixture) screen() []string { return strings.Split(ansi.Strip(f.model.View().Content), "\n") }

func (f *fixture) shows(want string) bool {
	return slices.ContainsFunc(f.screen(), func(l string) bool { return strings.Contains(l, want) })
}

func (f *fixture) click(label string) {
	f.t.Helper()
	for y, line := range f.screen() {
		if at := strings.Index(line, label); at >= 0 {
			x := len([]rune(line[:at]))
			f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y}, tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
			return
		}
	}
	f.t.Fatalf("no %q to click\n%s", label, strings.Join(f.screen(), "\n"))
}

// open shows the overview and waits for what it reads.
func (f *fixture) open() {
	f.t.Helper()
	f.click("Overview")
	f.sync()
}

// asked counts the requests for repositories since the last call, by name.
func (f *fixture) asked() map[string]int {
	out := map[string]int{}
	for _, r := range f.server.Requests() {
		if r.Method == api.MethodOverviewRepo {
			var p api.GitAt
			_ = json.Unmarshal([]byte(r.Params), &p)
			out[p.Repo]++
		}
	}
	return out
}

func (f *fixture) snapshot(name string) {
	f.t.Helper()
	var b strings.Builder
	for _, line := range f.screen() {
		b.WriteString(strings.TrimRight(line, " ") + "\n")
	}
	path := filepath.Join("testdata", name+".txt")
	if os.Getenv("QCREW_SNAP_UPDATE") == "1" {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			f.t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			f.t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		f.t.Fatal(err)
	}
	if got := b.String(); got != strings.ReplaceAll(string(want), "\r\n", "\n") {
		f.t.Errorf("screen differs from %s\n%s", path, got)
	}
}

func agent(f *fixture) {
	sp, tab := f.client.Tab()
	f.server.Describe(api.Pane{ID: tab.PaneIDs()[0], Status: api.StatusRunning, Agent: "claude", AgentStatus: api.AgentWorking})
	f.server.SetAgents(sp.ID, api.AgentWorking)
	f.sync()
}

func TestOverview(t *testing.T) {
	f := start(t, 100, 30, demo())
	agent(f)
	f.open()
	f.snapshot("wide")
	if f.shows("\u202e") {
		t.Error("an untrusted name is drawn as it is")
	}
}

func TestNarrowOverviewOpensByTap(t *testing.T) {
	f := start(t, 50, 24, demo())
	f.click("switch")
	f.click("Overview")
	f.sync()
	f.snapshot("narrow")
	f.click("code")
	f.sync()
	if !f.shows("[Repo: code]") {
		t.Errorf("the repository is not shown\n%s", strings.Join(f.screen(), "\n"))
	}
}

func TestClickAndEnterOpenTheRepository(t *testing.T) {
	f := start(t, 100, 30, demo())
	f.open()
	f.click("12 commits")
	f.sync()
	if !f.shows("[Repo: demo]") {
		t.Fatalf("the folder of the space is not shown\n%s", strings.Join(f.screen(), "\n"))
	}
	f.click("Overview")
	f.sync()
	f.click("worktree tree") // inside the space, so it opens itself
	f.sync()
	if !f.shows("[Repo: tree]") {
		t.Fatalf("the worktree is not shown\n%s", strings.Join(f.screen(), "\n"))
	}
	f.click("Overview")
	f.sync()
	for _, k := range []tea.Key{{Code: tea.KeyHome}, {Code: tea.KeyDown}, {Code: tea.KeyDown}, {Code: tea.KeyDown}, {Code: tea.KeyEnter}} {
		f.send(tea.KeyPressMsg(k))
	}
	f.sync()
	if !f.shows("[Repo: code]") {
		t.Fatalf("enter did not open the selected repository\n%s", strings.Join(f.screen(), "\n"))
	}
}

func TestAHangingRepositoryHoldsUpNoOther(t *testing.T) {
	d := &fake{repos: []string{"a", "b", "c", "d", "e", "f"}, byName: map[string]api.OverviewRepo{}, silent: map[string]bool{"a": true}}
	for _, name := range d.repos {
		d.byName[name] = simple("branch-" + name)
	}
	f := start(t, 100, 40, d)
	f.server.Requests()
	f.open()
	f.wait("the other repositories", func() bool { return f.shows("branch-f") })
	for _, name := range d.repos[1:] {
		if !f.shows("branch-" + name) {
			t.Errorf("no values of %s", name)
		}
	}
	if !f.shows("Loading…") {
		t.Error("the hanging repository does not say that it loads")
	}
	f.send(tickMsg{f.area.beat})
	f.sync()
	if got := f.asked(); got["a"] != 1 || got["b"] != 2 {
		t.Errorf("requests: %v", got)
	}
}

func TestNothingNewIsReadAfterLeaving(t *testing.T) {
	d := &fake{repos: []string{"a", "b", "c", "d", "e", "f"}, byName: map[string]api.OverviewRepo{}, gate: make(chan struct{})}
	release := sync.OnceFunc(func() { close(d.gate) })
	f := start(t, 100, 40, d)
	t.Cleanup(release) // runs before the server is closed
	f.server.Requests()
	f.click("Overview")
	f.wait("the first requests", func() bool { return f.area.running == parallel })
	f.send(tea.KeyPressMsg{Code: tea.KeyEscape})
	if f.area.shown {
		t.Fatal("the overview is still on the screen")
	}
	release()
	f.sync()
	f.send(tickMsg{f.area.beat})
	f.sync()
	total := 0
	for _, n := range f.asked() {
		total += n
	}
	if total != parallel {
		t.Errorf("%d repositories were read, want %d", total, parallel)
	}
}

func TestCodeIsAskedOncePerCommit(t *testing.T) {
	d := demo()
	f := start(t, 100, 30, d)
	f.server.Requests()
	f.open()
	codes := func() (n int) {
		for _, r := range f.server.Requests() {
			if r.Method == api.MethodOverviewCode {
				n++
			}
		}
		return n
	}
	first := 0 // one for each of the two with a commit, and the second is never answered
	f.wait("both requests", func() bool { first += codes(); return first >= 2 })
	if first != 2 || !f.shows("12.3k lines (incomplete)") {
		t.Errorf("%d requests\n%s", first, strings.Join(f.screen(), "\n"))
	}
	for range 3 {
		f.send(tickMsg{f.area.beat})
		f.sync()
	}
	if n := codes(); n != 0 {
		t.Errorf("%d more requests while one is open or nothing changed", n)
	}
}

func TestSharesAddUpTo100(t *testing.T) {
	for _, lines := range [][]int{{1, 1, 1}, {10000, 1500, 800, 45}, {999, 1}, {5}} {
		total := 0
		for _, p := range percents(lines) {
			total += p
		}
		if total != 100 {
			t.Errorf("%v: %d", lines, total)
		}
	}
	c := &api.OverviewCode{Lines: 1000, Languages: []api.OverviewLanguage{{Name: "Go", Lines: 999}, {Name: "C", Lines: 1}}}
	if got := codeLine(&row{code: c}, 80); got != "1.0k lines · Go 100% · C <1%" {
		t.Errorf("%q", got)
	}
	if got := codeLine(&row{code: c}, 25); got != "1.0k lines · Go 100% · other <1%" && got != "1.0k lines" {
		t.Errorf("narrow: %q", got)
	}
}

func TestRepositoryMenuCopiesAndInsertsThePath(t *testing.T) {
	f := start(t, 140, 40, demo())
	f.open()
	f.wait("the worktrees", func() bool { return f.shows("worktree far") })
	var asked []api.PathAt
	f.server.Answer(api.MethodPathOf, func(raw json.RawMessage) (any, string) {
		var at api.PathAt
		_ = json.Unmarshal(raw, &at)
		asked = append(asked, at)
		return api.FullPath{Path: "/work/demo/code"}, ""
	})
	menu := func(label string, button tea.MouseButton) {
		t.Helper()
		for y, line := range f.screen() {
			if at := strings.Index(line, label); at >= 0 {
				x := len([]rune(line[:at]))
				_, cmd := f.model.Update(tea.MouseClickMsg{Button: button, X: x, Y: y})
				if button == tea.MouseLeft {
					f.run(cmd) // the wait for a long press
				}
				f.send(tea.MouseReleaseMsg{Button: button, X: x, Y: y})
				return
			}
		}
		t.Fatalf("no %q\n%s", label, strings.Join(f.screen(), "\n"))
	}
	menu("code", tea.MouseRight)
	f.click("Copy path")
	f.sync()
	menu("worktree far", tea.MouseRight)
	f.click("Insert path into shell")
	f.sync()
	f.open()                    // inserting went back to the terminal
	menu("code", tea.MouseLeft) // held: a long press
	f.click("Copy path")
	f.sync()
	if len(asked) != 3 || asked[0].Path != "code" || asked[1].Root != "/elsewhere/far" || asked[2].Path != "code" {
		t.Errorf("asked %+v", asked)
	}
}

// run does what a command asks for and passes on what comes of it.
func (f *fixture) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch m := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range m {
			f.run(c)
		}
	case nil:
	default:
		f.send(m)
	}
}

func TestPageMenuCopiesAndInsertsThePath(t *testing.T) {
	f := start(t, 100, 40, single())
	f.openPage()
	var asked []api.PathAt
	f.server.Answer(api.MethodPathOf, func(raw json.RawMessage) (any, string) {
		var at api.PathAt
		_ = json.Unmarshal(raw, &at)
		asked = append(asked, at)
		return api.FullPath{Path: "/work/demo"}, ""
	})
	side := 100 - f.area.width
	open := func(line string) {
		t.Helper()
		y := slices.IndexFunc(f.screen(), func(l string) bool { return strings.Contains(l, line) })
		f.send(tea.MouseClickMsg{Button: tea.MouseRight, X: side + 4, Y: y}, tea.MouseReleaseMsg{Button: tea.MouseRight, X: side + 4, Y: y})
	}
	open("Branch")
	if !f.shows("Open as space") {
		t.Fatalf("no menu of the page\n%s", strings.Join(f.screen(), "\n"))
	}
	f.click("Insert path into shell")
	f.sync()
	f.sent(api.MethodPanePaste)
	f.open()
	open("far")
	f.click("Insert path into shell")
	f.sync()
	if len(asked) != 2 || asked[0].Path != "" || asked[0].Root != "" || asked[1].Root != "/elsewhere/far" {
		t.Errorf("asked %+v", asked)
	}
}

// single is a space with one repository, which has linked working trees and many languages.
func single() *fake {
	d := demo()
	d.repos = []string{"", "tree"}
	d.code[""] = api.OverviewCode{Commit: "1234567890", Lines: 42300, Languages: []api.OverviewLanguage{
		{Name: "Go", Lines: 30000}, {Name: "SQL", Lines: 5000}, {Name: "Shell", Lines: 3000}, {Name: "YAML", Lines: 1500},
		{Name: "Markdown", Lines: 1200}, {Name: "CSS", Lines: 800}, {Name: "HTML", Lines: 500}, {Name: "Nix", Lines: 300}}}
	return d
}

func (f *fixture) openPage() {
	f.t.Helper()
	f.open()
	f.wait("the code lines", func() bool { return f.shows("42.3k") })
}

func TestPageInColumns(t *testing.T) {
	f := start(t, 160, 40, single())
	agent(f)
	f.openPage()
	f.snapshot("page160")
}

func TestPageInOneColumn(t *testing.T) {
	f := start(t, 80, 50, single())
	agent(f)
	f.openPage()
	f.snapshot("page80")
}

func TestPageOnAPhone(t *testing.T) {
	f := start(t, 40, 56, single())
	agent(f)
	f.click("switch")
	f.openPage()
	f.snapshot("page40")
}

func TestPageOfAnEmptyRepository(t *testing.T) {
	d := &fake{repos: []string{""}, byName: map[string]api.OverviewRepo{"": {Path: "/work/demo",
		Tree: api.OverviewTree{Branch: "main", Unborn: true}}}}
	f := start(t, 100, 30, d)
	f.open()
	f.snapshot("empty")
}

func TestPageWithoutUpstreamScrolls(t *testing.T) {
	d := single()
	r := d.byName[""]
	r.Tree = api.OverviewTree{Branch: "local"}
	r.Worktrees = nil
	d.byName[""] = r
	d.repos = []string{""}
	f := start(t, 80, 14, d)
	f.open()
	f.snapshot("short")
	if !f.shows("no upstream") || !f.shows("┃") {
		t.Fatal("no upstream or no scrollbar")
	}
	x := f.area.width - 1
	side := 80 - f.area.width
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: side + x, Y: 2},
		tea.MouseMotionMsg{Button: tea.MouseLeft, X: side + x, Y: 9},
		tea.MouseReleaseMsg{Button: tea.MouseLeft, X: side + x, Y: 9})
	if f.shows("Branch") || f.area.rowOf(f.area.at, "").top == 0 {
		t.Errorf("dragging did not scroll\n%s", strings.Join(f.screen(), "\n"))
	}
}

func TestPageActions(t *testing.T) {
	f := start(t, 100, 40, single())
	agent(f)
	f.openPage()
	f.server.Requests()
	f.click("claude working")
	f.sync()
	f.sent(api.MethodPaneFocus)
	f.click("Overview")
	f.sync()
	f.click("[Open as space]")
	f.sync()
	f.sent(api.MethodSpaceCreate)
}

func (f *fixture) sent(method string) {
	f.t.Helper()
	all := f.server.Requests()
	for _, r := range all {
		if r.Method == method {
			return
		}
	}
	f.t.Errorf("no %s among %v", method, all)
}
