package server

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/codelimits"
	"github.com/castrowithcee/qatlas-kit/codemetrics"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

func TestOtherAgentsInTheRepository(t *testing.T) {
	during := func(o *promptTest) { o.says("working"); o.says("idle") }
	resting := func(*promptTest) {}
	for name, tc := range map[string]struct {
		dir  string // below the folder of the repository
		acts func(*promptTest)
		want error
	}{
		"at work":                       {"a", func(o *promptTest) { o.says("working") }, errNotAlone},
		"at work only meanwhile":        {"a", during, errNotAlone},
		"asks something":                {"a", func(o *promptTest) { o.says("blocked") }, errNotAlone},
		"below the same repository":     {"a/below", during, errNotAlone},
		"in a repository inside":        {"a/inner", during, errNotAlone},
		"in the folder around":          {".", during, errNotAlone},
		"at work in another repository": {"b", during, nil},
		"at rest":                       {"a", resting, nil},
		"without a status": {"a", func(o *promptTest) {
			o.term.print(o.T, "\x1b]7501;state=clear:app=claude-code\x1b\\")
			o.says("idle")
		}, errNotAlone},
		"in an unknown folder": {"a", func(o *promptTest) { o.term.setDir(""); during(o) }, errNotAlone},
		"gone since it worked": {"a", func(o *promptTest) {
			during(o)
			o.c.must(api.MethodPaneClose, api.Target{ID: o.pane}, nil)
		}, errNotAlone},
	} {
		t.Run(name, func(t *testing.T) {
			p := startTelling(t, tellOn+smallFiles)
			around := filepath.Dir(p.repo)
			for _, repo := range []string{"b", filepath.Join("a", "inner")} {
				gitAt(t, filepath.Join(around, repo), "init", "-q", "-b", "main")
			}
			dir := filepath.Join(around, filepath.FromSlash(tc.dir))
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if tc.dir == "." {
				gitAt(t, around, "init", "-q", "-b", "main")
			}
			other := p.another(dir)
			sent := p.sent()
			p.begin()
			p.write("x.go", shortFile(9))
			tc.acts(other)
			if err := p.end(); tc.want == nil {
				p.told(err, sent)
			} else {
				p.untold(err, tc.want)
			}
		})
	}
}

// An agent that is at work already when the other one begins counts as well.
func TestOtherAgentWasAtWorkBefore(t *testing.T) {
	p := startTelling(t, tellOn+smallFiles)
	other := p.another(p.repo)
	other.says("working")
	p.begin()
	other.says("idle")
	p.write("x.go", shortFile(9))
	p.untold(p.end(), errNotAlone)
}

func TestTellAboutUntrustedNames(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no such names there")
	}
	p := startTelling(t, tellOn+smallFiles)
	sent := p.sent()
	p.begin()
	p.write("a\nb\x1b[201~\r\u202e.go", shortFile(9))
	p.write("@types/"+strings.Repeat("long", 50)+"/"+strings.Repeat("name", 50)+".go", shortFile(9))
	for i := range maxTold + 1 {
		p.write(fmt.Sprintf("n%02d.go", i), shortFile(8))
	}
	text := p.told(p.end(), sent)
	lines := strings.Split(text, "\n")
	if len(lines) != maxTold+3 || lines[len(lines)-1] != tellEnd || lines[len(lines)-2] != "and 3 more" {
		t.Errorf("sent\n%s", text)
	}
	if !strings.Contains(text, `- a\nb\x1b[201~\r\u202e.go: 9 lines`) || strings.ContainsAny(text, "\x1b\r\u202e") {
		t.Errorf("sent %q", text)
	}
	for _, line := range lines {
		if len([]rune(line)) > maxToldLine {
			t.Errorf("%d characters: %s", len([]rune(line)), line)
		}
	}
	// Only what it named counts as told.
	id := p.s.pane(p.pane).agentID()
	rest := []codelimits.Entry{
		{Target: codelimits.Target{Path: "n00.go"}, Over: []codelimits.Excess{{Rule: codelimits.LinesCode, Value: 8}}},
		{Target: codelimits.Target{Path: "n20.go"}, Over: []codelimits.Excess{{Rule: codelimits.LinesCode, Value: 8}}},
	}
	root, err := filepath.EvalSymlinks(p.repo)
	if err != nil {
		t.Fatal(err)
	}
	news, err := p.s.telling.told.news(id, root, rest)
	if err != nil || len(news) != 1 || news[0].Path != "n20.go" {
		t.Errorf("not told yet: %+v, %v", news, err)
	}
}

// The next server knows what the same agent was told, by its process or its conversation.
func TestToldOutlivesTheServer(t *testing.T) {
	file := filepath.Join(t.TempDir(), toldFile)
	over := func(value int) []codelimits.Entry {
		return []codelimits.Entry{{Target: codelimits.Target{Path: "x.go"}, Over: []codelimits.Excess{{Rule: codelimits.LinesCode, Value: value}}}}
	}
	id := agentID{Pane: "p_1", Agent: "claude", Process: pty.ProcessID{PID: 7, Start: 3}, Session: "s 1"}
	first := toldAgents{file: file}
	if _, err := first.note(id, "/r", over(9)); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		id   agentID
		root string
		size int
		news int
	}{
		"the same":               {id, "/r", 9, 0},
		"grown":                  {id, "/r", 10, 1},
		"another repository":     {id, "/o", 9, 1},
		"the same process":       {agentID{Pane: "p_1", Agent: "claude", Process: id.Process, Session: "s 2"}, "/r", 9, 0},
		"resumed":                {agentID{Pane: "p_2", Agent: "claude", Process: pty.ProcessID{PID: 8}, Session: "s 1"}, "/r", 9, 0},
		"another one":            {agentID{Pane: "p_1", Agent: "claude", Process: pty.ProcessID{PID: 7, Start: 4}}, "/r", 9, 1},
		"another kind of agents": {agentID{Pane: "p_1", Agent: "codex", Process: id.Process, Session: "s 1"}, "/r", 9, 1},
	} {
		next := toldAgents{file: file}
		if news, err := next.news(tc.id, tc.root, over(tc.size)); err != nil || len(news) != tc.news {
			t.Errorf("%s: %+v, %v", name, news, err)
		}
	}
	undo, err := first.note(id, "/r", over(12))
	if err != nil {
		t.Fatal(err)
	}
	undo()
	next := toldAgents{file: file}
	if news, err := next.news(id, "/r", over(10)); err != nil || len(news) != 1 {
		t.Errorf("after it was not sent: %+v, %v", news, err)
	}
	put(t, file, "{broken")
	next = toldAgents{file: file}
	if _, err := next.news(id, "/r", over(20)); err == nil {
		t.Error("a file that cannot be read is taken for an empty one")
	}
}

func TestToldHasAnEnd(t *testing.T) {
	var all toldAgents
	entries := make([]codelimits.Entry, maxToldSizes+1)
	for i := range entries {
		entries[i] = codelimits.Entry{Target: codelimits.Target{Path: fmt.Sprint(i)}, Over: []codelimits.Excess{{Rule: codelimits.LinesCode, Value: 1}}}
	}
	if _, err := all.note(agentID{Session: "much"}, "/r", entries); err == nil {
		t.Error("the sizes of one agent have no end")
	}
	for i := range maxToldAgents + 5 {
		if _, err := all.note(agentID{Session: fmt.Sprint(i)}, "/r", entries[:1]); err != nil {
			t.Fatal(err)
		}
	}
	if len(all.agents) != maxToldAgents || all.agents[maxToldAgents-1].Session != fmt.Sprint(maxToldAgents+4) {
		t.Errorf("%d agents", len(all.agents))
	}
}

// Which changes of the status begin a work, and which end it.
func TestWorkBegins(t *testing.T) {
	const idle, working, blocked, unknown = api.AgentIdle, api.AgentWorking, api.AgentBlocked, "unknown"
	for name, tc := range map[string]struct {
		resumed bool
		states  []string
		works   int
	}{
		"rest and work":                 {false, []string{idle, working, idle}, 1},
		"at work from the start":        {false, []string{unknown, working}, 1},
		"at work under a new server":    {true, []string{unknown, working, blocked, working}, 0},
		"rested under a new server":     {true, []string{unknown, working, idle, working}, 1},
		"a question before the work":    {false, []string{idle, blocked, working}, 1},
		"a question during the work":    {false, []string{idle, working, blocked, working, idle}, 1},
		"a question that is no work":    {false, []string{idle, blocked, idle}, 0},
		"a short rest during the work":  {false, []string{idle, working, idle, working}, 1},
		"the end and another beginning": {false, []string{idle, working, "", idle, working}, 2},
	} {
		tell := newLargeTell(Options{})
		p := &pane{quit: make(chan struct{}), launch: launch{resume: tc.resumed}}
		run, seen := uint64(1), map[*largeWork]bool{}
		for _, status := range tc.states {
			now := agentStand{run: run, agent: "claude", status: status, resting: status == idle}
			if status == "" {
				now = agentStand{run: run + 1}
				run += 2
			}
			tell.noteAgent(p, now)
			for w := range tell.works {
				seen[w] = true
			}
		}
		if len(seen) != tc.works {
			t.Errorf("%s: %d works, want %d", name, len(seen), tc.works)
		}
		close(p.quit)
		tell.noteAgent(p, agentStand{run: run, agent: "claude", status: working})
		if len(tell.agents) != 0 {
			t.Errorf("%s: a closed pane counts", name)
		}
	}
}

func TestGrown(t *testing.T) {
	file := func(path string, lines int, funcs ...int) codemetrics.FileResult {
		f := codemetrics.File{Path: path, Language: "go", Lines: lines, Code: lines, Chars: lines}
		for i, n := range funcs {
			f.Funcs = append(f.Funcs, codemetrics.Func{Name: fmt.Sprint("F", i), Start: 1, End: n})
		}
		return codemetrics.FileResult{File: f}
	}
	before := codemetrics.Result{
		Files:   []codemetrics.FileResult{file("same.go", 900), file("more.go", 900), file("a/moved.go", 900), file("split.go", 900, 100)},
		Skipped: []codemetrics.Skipped{{Path: "unread.go"}},
	}
	now := codemetrics.Result{Files: []codemetrics.FileResult{file("same.go", 900), file("more.go", 901), file("b/moved.go", 900),
		file("split.go", 10), file("part.go", 400, 100), file("unread.go", 900), file("new.go", 501), file("fine.go", 500)}}
	var got []string
	for _, e := range grown(before, now, codelimits.Config{}.For("")) {
		got = append(got, e.Path)
	}
	if want := []string{"more.go", "new.go"}; !slices.Equal(got, want) {
		t.Errorf("grown %q, want %q", got, want)
	}
}
