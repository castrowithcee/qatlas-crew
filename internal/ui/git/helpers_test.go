package git

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look/looktest"
)

const deadline = 30 * time.Second

// repo is what the imitated server knows of one repository.
type repo struct {
	changes []api.GitChange
	diffs   map[string]api.GitDiff // by path, "+" before it for the staged side
	stamp   int                    // counts changes of contents
}

// disk is the imitated server. Only set changes it while it answers.
type disk struct {
	change chan func()
	root   string
	repos  []string
	byName map[string]*repo
	part   int // lines per part of a diff, 0 for all
	now    time.Time
	fail   bool // the repositories cannot be read

	sent      []string         // the changing requests, "method params"
	refuse    bool             // changes are refused
	committed api.GitCommitted // the answer of the next commit
	last      api.GitLast

	commits  int // of the history, numbered from 1, the oldest
	upstream string
	ahead    int
	behind   int
	branches []api.GitBranch
	stashes  []api.GitStash
	done     api.GitDone // the answer of the next action
	job      api.GitJob  // the answer of every read of a job, with Done once it is cancelled
	body     string      // of every commit, instead of the usual one
}

func newDisk() *disk {
	return &disk{
		change: make(chan func(), 16), root: "/work/demo", repos: []string{""},
		byName: map[string]*repo{"": {diffs: map[string]api.GitDiff{}}},
		now:    time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC),
	}
}

func (d *disk) set(fn func()) { d.change <- fn }

func (d *disk) apply() {
	for {
		select {
		case fn := <-d.change:
			fn()
		default:
			return
		}
	}
}

func decode[T any](raw json.RawMessage) (v T) {
	_ = json.Unmarshal(raw, &v)
	return v
}

func (d *disk) list(json.RawMessage) (any, string) {
	d.apply()
	if d.fail {
		return nil, api.CodeInvalid
	}
	return api.GitRepos{Root: d.root, Repos: d.repos}, ""
}

func (d *disk) status(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.GitStatusRead](raw)
	r := d.byName[p.Repo]
	if r == nil {
		return nil, api.CodeNotFound
	}
	rev := fmt.Sprint(r.stamp, r.changes)
	rev += fmt.Sprint(d.commits)
	if rev == p.Revision {
		return api.GitStatus{Revision: rev, Unchanged: true}, ""
	}
	return api.GitStatus{Revision: rev, Branch: "main", Commit: commitID(d.commits), Changes: r.changes, Total: len(r.changes),
		Upstream: d.upstream, Ahead: d.ahead, Behind: d.behind}, ""
}

func (d *disk) diff(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.GitDiffRead](raw)
	name := p.Path
	if p.Staged {
		name = "+" + name
	}
	out, ok := d.byName[p.Repo].diffs[name]
	if !ok {
		return nil, api.CodeNotFound
	}
	out.Revision = fmt.Sprint(out.Hunks)
	if d.part > 0 {
		out = slice(out, p.Offset, d.part)
	}
	return out, ""
}

func commitID(n int) string { return fmt.Sprintf("%07d%033d", n, 0) }

// commitOf is the commit n of the history, one a day.
func commitOf(n int) api.GitCommit {
	return api.GitCommit{
		ID: commitID(n), Author: "Ada Example", Subject: fmt.Sprintf("Commit number %d", n),
		When: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC).AddDate(0, 0, n%300).UnixMilli(),
	}
}

func (d *disk) log(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.GitLogRead](raw)
	newest := d.commits
	if p.From != "" {
		newest = d.commits / 2
	}
	out := api.GitHistory{Commits: []api.GitCommit{}}
	step, first := 1, newest
	if p.Path != "" { // every second commit changes the file
		step, first = 2, newest-newest%2
	}
	n := first - p.Skip*step
	for ; n > 0 && len(out.Commits) < p.Limit; n -= step {
		out.Commits = append(out.Commits, commitOf(n))
	}
	if n > 0 {
		out.Next = p.Skip + len(out.Commits)
	}
	if d.commits == newest && p.Skip == 0 && len(out.Commits) > 0 {
		out.Commits[0].Refs = "HEAD -> main"
	}
	return out, ""
}

func (d *disk) commit(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.GitCommitRead](raw)
	var n int
	_, _ = fmt.Sscanf(p.Commit[:7], "%d", &n)
	c := commitOf(n)
	c.Body = "Why it was done,\nin two lines \u202e."
	if d.body != "" {
		c.Body = d.body
	}
	files := []api.GitChange{{Path: "main.go", Index: "M"}, {Path: "docs/new.md", From: "docs/old.md", Index: "R"}}
	return api.GitCommitFiles{Commit: c, Files: files, Total: 3, Truncated: true}, ""
}

func (d *disk) commitDiff(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.GitCommitDiffRead](raw)
	out := api.GitDiff{Revision: p.Commit + p.Path, Hunks: []api.GitHunk{hunk(1, "+in "+p.Path, "+more", "+lines")}}
	if d.part > 0 {
		out = slice(out, p.Offset, d.part)
	}
	return out, ""
}

func (d *disk) branchList(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.GitBranchesRead](raw)
	rev := fmt.Sprint(d.branches, d.commits)
	if rev == p.Revision {
		return api.GitBranches{Revision: rev, Unchanged: true}, ""
	}
	return api.GitBranches{Revision: rev, Branches: slices.Clone(d.branches), Total: len(d.branches) + 1, Truncated: true}, ""
}

func (d *disk) stashList(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.GitStashRead](raw)
	rev := fmt.Sprint(d.stashes)
	if rev == p.Revision {
		return api.GitStashes{Revision: rev, Unchanged: true}, ""
	}
	return api.GitStashes{Revision: rev, Stashes: slices.Clone(d.stashes), Total: len(d.stashes)}, ""
}

func (d *disk) jobRead(raw json.RawMessage) (any, string) {
	d.apply()
	p := decode[api.GitJobRead](raw)
	out := d.job
	out.Lines = out.Lines[min(p.From, len(out.Lines)):]
	out.Next = len(d.job.Lines)
	return out, ""
}

// changed records a request that changes something and answers it.
func (d *disk) changed(method string) func(json.RawMessage) (any, string) {
	return func(raw json.RawMessage) (any, string) {
		d.apply()
		d.sent = append(d.sent, method+" "+string(raw))
		switch {
		case d.refuse:
			return nil, api.CodeInvalid
		case method == api.MethodGitCommitLast:
			return d.last, ""
		case method == api.MethodGitCommitCreate:
			return d.committed, ""
		case method == api.MethodGitFetch || method == api.MethodGitPull || method == api.MethodGitPush:
			return api.GitStarted{Job: "1"}, ""
		case method == api.MethodGitJobCancel:
			d.job.Done, d.job.Failed, d.job.Hint = true, true, "Cancelled."
		case strings.HasPrefix(method, "git.branch.") || strings.HasPrefix(method, "git.stash."):
			return d.done, ""
		}
		return struct{}{}, ""
	}
}

// slice cuts the part of n lines from offset on out of a diff, as the server does.
func slice(all api.GitDiff, offset, n int) api.GitDiff {
	out := all
	out.Hunks = nil
	at, end := 0, offset+n
	for _, h := range all.Hunks {
		from, to := max(offset-at, 0), min(end-at, len(h.Lines))
		at += len(h.Lines)
		if from >= to {
			continue
		}
		part := h
		part.Lines, part.Resumed = h.Lines[from:to], from > 0
		out.Hunks = append(out.Hunks, part)
	}
	if end < at {
		out.Next = end
	}
	return out
}

func hunk(start int, lines ...string) api.GitHunk {
	return api.GitHunk{OldStart: start, OldLines: len(lines), NewStart: start, NewLines: len(lines), Lines: lines}
}

func modified(path string) api.GitChange { return api.GitChange{Path: path, Tree: "M"} }

type fixture struct {
	t      *testing.T
	server *clienttest.Server
	client *client.Client
	model  *ui.Model
	area   *Area
	diff   *Area // of the tab for diffs, the last one made
	disk   *disk
	clock  time.Time
	side   *ui.Sidebar
	copies []string // what the clipboard of the terminal got
}

func start(t *testing.T, width, height int, d *disk, lacks ...string) *fixture {
	t.Helper()
	server, conn := clienttest.Start(t, func(s *state.Session) { s.NewSpace("demo", "") }, lacks...)
	server.Answer(api.MethodGitRepos, d.list)
	server.Answer(api.MethodGitStatus, d.status)
	server.Answer(api.MethodGitDiff, d.diff)
	server.Answer(api.MethodGitLog, d.log)
	server.Answer(api.MethodGitCommit, d.commit)
	server.Answer(api.MethodGitCommitDiff, d.commitDiff)
	server.Answer(api.MethodGitBranches, d.branchList)
	server.Answer(api.MethodGitStashList, d.stashList)
	server.Answer(api.MethodGitJobRead, d.jobRead)
	for _, m := range []string{api.MethodGitStage, api.MethodGitUnstage, api.MethodGitLines, api.MethodGitDiscard,
		api.MethodGitCommitCreate, api.MethodGitCommitLast, api.MethodGitBranchCreate, api.MethodGitBranchSwitch,
		api.MethodGitStashPush, api.MethodGitStashApply, api.MethodGitStashPop, api.MethodGitStashDrop,
		api.MethodGitFetch, api.MethodGitPull, api.MethodGitPush, api.MethodGitJobCancel} {
		server.Answer(m, d.changed(m))
	}
	quiet := config.Default().Notify
	quiet.Copied = false // a test would wait for the end of its hint
	side := &ui.Sidebar{Alerts: &ui.Alerts{Settings: func() config.Notify { return quiet }}}
	side.UndoAfter = func(time.Duration, func(time.Time) tea.Msg) tea.Cmd { return nil }
	room := ui.PaneRoom(width, height, side)
	c, err := client.Attach(conn, room, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	area := New(c)
	f := &fixture{t: t, server: server, client: c, area: area, disk: d, clock: d.now, side: side}
	still := func(a *Area) *Area {
		a.after = func(time.Duration, func(time.Time) tea.Msg) tea.Cmd { return nil }
		a.now, a.zone = func() time.Time { return f.clock }, time.UTC
		return a
	}
	still(area)
	f.model = ui.NewModel(c, room, side, func(_ *client.Client, t *state.Tab) ui.Area {
		if t.Kind == state.KindDiff {
			f.diff = still(NewDiff(c))
			return f.diff
		}
		return area
	})
	f.send(tea.WindowSizeMsg{Width: width, Height: height})
	f.settle()
	sp, _ := c.Tab()
	server.SetGit(sp.ID, api.Git{Branch: "main"})
	f.settle()
	server.Requests()
	return f
}

// opened starts with the area on the screen.
func opened(t *testing.T, width, height int, d *disk, lacks ...string) *fixture {
	t.Helper()
	f := start(t, width, height, d, lacks...)
	f.tabbed()
	return f
}

// tabbed shows the area in a tab, as earlier versions and commands do. There it has the whole width.
func (f *fixture) tabbed() {
	f.t.Helper()
	sp, _ := f.client.Tab()
	f.client.OpenTab(api.TabOpen{Kind: state.KindGit, Space: sp.ID}, func(_ api.TabOpened, err error) {
		if err != nil {
			f.t.Error(err)
		}
	})
	f.settle()
}

// hide shows the terminal in place of the area, whose answers are still on their way.
func (f *fixture) hide() {
	sp, _ := f.client.Tab()
	f.client.Act(api.MethodTabSelect, api.Target{ID: sp.Tabs[0].ID})
}

func (f *fixture) send(msgs ...tea.Msg) {
	for _, m := range msgs {
		_, cmd := f.model.Update(m)
		f.run(cmd)
	}
}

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
		if fmt.Sprintf("%T", m) == "tea.setClipboardMsg" {
			f.copies = append(f.copies, fmt.Sprint(m))
			return
		}
		f.send(m)
	}
}

// idle reports that no request of the area is open.
func (f *fixture) idle() bool {
	p := f.area.at
	return !p.asked && !slices.ContainsFunc(p.views, busy) && (f.diff == nil || !slices.ContainsFunc(f.diff.at.views, busy))
}

func busy(v view) bool {
	switch v := v.(type) {
	case *changes:
		return v.asking || v.fetching
	case *history:
		c := v.commit
		return v.log.asking || v.log.loading || c != nil && (c.asking || c.fetching)
	case *branches:
		return v.asking
	case *stashes:
		return v.asking
	}
	return false
}

func (f *fixture) settle() {
	f.t.Helper()
	for range 3 {
		answered := false
		f.client.Call(api.MethodStateGet, nil, func(json.RawMessage, error) { answered = true })
		testutil.WaitFor(f.t, deadline, "the answers", func() bool {
			f.send(ui.Wake())
			return answered && f.idle()
		})
	}
}

func (f *fixture) screen() []string {
	out := strings.Split(ansi.Strip(f.model.View().Content), "\n")
	for _, problem := range looktest.Untipped(f.area.targets, f.area.TipAt) {
		f.t.Error(problem) // every button on the screen explains itself
	}
	if f.diff != nil {
		for _, problem := range looktest.Untipped(f.diff.targets, f.diff.TipAt) {
			f.t.Error(problem)
		}
	}
	return out
}

// rule measures the tooltips of the buttons on the screen.
func (f *fixture) rule() {
	f.t.Helper()
	looktest.WantRule(f.t, f.model, map[looktest.Case]int{})
}

func (f *fixture) shows(want string) bool {
	return slices.ContainsFunc(f.screen(), func(l string) bool { return strings.Contains(l, want) })
}

func (f *fixture) see(want ...string) {
	f.t.Helper()
	for _, w := range want {
		if !f.shows(w) {
			f.t.Fatalf("no %q on the screen\n%s", w, strings.Join(f.screen(), "\n"))
		}
	}
}

func (f *fixture) gone(want ...string) {
	f.t.Helper()
	for _, w := range want {
		if f.shows(w) {
			f.t.Fatalf("%q is on the screen\n%s", w, strings.Join(f.screen(), "\n"))
		}
	}
}

// find returns where the first text that reads as label is.
func (f *fixture) find(label string) (x, y int) {
	f.t.Helper()
	for y, line := range f.screen() {
		if at := strings.Index(line, label); at >= 0 {
			return utf8.RuneCountInString(line[:at]), y
		}
	}
	if icon := map[string]string{"Git": "⎇", "Files": "▱"}[label]; icon != "" { // a row without room for the names
		return f.find(icon)
	}
	f.t.Fatalf("no %q to click\n%s", label, strings.Join(f.screen(), "\n"))
	return 0, 0
}

func (f *fixture) click(label string) {
	f.t.Helper()
	x, y := f.find(label)
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
	f.settle()
}

func (f *fixture) rightClick(label string) {
	f.t.Helper()
	x, y := f.find(label)
	f.send(tea.MouseClickMsg{Button: tea.MouseRight, X: x, Y: y}, tea.MouseReleaseMsg{Button: tea.MouseRight, X: x, Y: y})
	f.settle()
}

func (f *fixture) press(keys ...tea.Key) {
	f.t.Helper()
	for _, k := range keys {
		f.send(tea.KeyPressMsg(k), tea.KeyReleaseMsg(k))
	}
	f.settle()
}

func letter(r rune) tea.Key { return tea.Key{Code: r, Text: string(r)} }

var (
	down  = tea.Key{Code: tea.KeyDown}
	enter = tea.Key{Code: tea.KeyEnter}
	esc   = tea.Key{Code: tea.KeyEscape}
)

func (f *fixture) refresh() {
	f.t.Helper()
	f.send(tickMsg{f.area.beat})
	f.settle()
}

func (f *fixture) changes() *changes { return f.area.current().(*changes) }

// snapshot compares the screen with a file. QCREW_SNAP_UPDATE=1 rewrites it.
func (f *fixture) snapshot(name string) {
	f.t.Helper()
	f.compare(name, f.screen())
}

// snapshotArea compares what the area alone draws in the given size.
func (f *fixture) snapshotArea(name string, width, height int) {
	f.t.Helper()
	out, _ := f.area.View(width, height, true)
	f.compare(name, strings.Split(ansi.Strip(out), "\n"))
}

// snapshotColors is snapshotArea with the style of each cell.
func (f *fixture) snapshotColors(name string, width, height int) {
	f.t.Helper()
	out, _ := f.area.View(width, height, true)
	cells := uv.NewScreenBuffer(width, height)
	uv.NewStyledString(out).Draw(cells, cells.Bounds())
	letters := map[string]rune{"": '.'}
	var all, legend []string
	for _, line := range cells.Lines {
		var text, styles strings.Builder
		for _, cell := range line {
			s := ""
			if !cell.Style.IsZero() {
				s = cell.Style.String()
			}
			if _, ok := letters[s]; !ok {
				letters[s] = rune('a' + len(letters) - 1)
				legend = append(legend, fmt.Sprintf("%c %q", letters[s], s))
			}
			text.WriteString(cell.Content)
			styles.WriteRune(letters[s])
		}
		all = append(all, text.String(), styles.String())
	}
	f.compare(name, append(all, legend...))
}

func (f *fixture) compare(name string, lines []string) {
	f.t.Helper()
	var b strings.Builder
	for _, line := range lines {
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
