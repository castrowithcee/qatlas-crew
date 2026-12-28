package server

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

const altScreen, mainScreen = "\x1b[?1049h", "\x1b[?1049l"

var (
	promptJob = pty.Process{Name: "sh", Args: []string{"sh"}, Own: true, ID: pty.ProcessID{PID: 1, Start: 1}}
	editorJob = pty.Process{Name: "vim", Args: []string{"vim", "a b"}, ID: pty.ProcessID{PID: 2, Start: 2}}
	helperJob = pty.Process{Name: "helper", Args: []string{"helper"}, ID: pty.ProcessID{PID: 3, Start: 3}}
)

// quietShell takes the shell of the user and its files out of a test.
func quietShell(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	for k, v := range map[string]string{
		"SHELL": "/bin/sh", "HOME": home, "USERPROFILE": home, "ENV": "",
		"POWERSHELL_UPDATECHECK": "Off", "POWERSHELL_TELEMETRY_OPTOUT": "1",
	} {
		t.Setenv(k, v)
	}
}

func (p *pane) programNow() (program []string, ended bool) {
	p.infoMu.Lock()
	defer p.infoMu.Unlock()
	return p.front.program, !p.front.end.IsZero()
}

func (s *testServer) waitProgram(id state.ID, want ...string) {
	s.t.Helper()
	testutil.WaitFor(s.t, deadline, "the program", func() bool {
		p := s.pane(id)
		if p == nil { // the server is still starting
			return false
		}
		got, ended := p.programNow()
		return slices.Equal(got, want) && !ended
	})
}

// lookNow looks at the program in front as it is once the output so far is taken.
func (s *testServer) lookNow(id state.ID, alt bool) {
	s.t.Helper()
	p := s.pane(id)
	var term pty.Terminal
	testutil.WaitFor(s.t, deadline, "the screen", func() bool {
		p.inMu.Lock()
		term = p.term
		p.inMu.Unlock()
		p.infoMu.Lock()
		defer p.infoMu.Unlock()
		return term != nil && p.alt == alt
	})
	p.noteProgram(term, lookAtJob(term, s.opts.Agents))
}

// machine is a session whose holder ends between two servers, as at a restart of
// the machine.
type machine struct {
	*testing.T
	dir string
}

func (m machine) start(change ...func(*Options)) (*testServer, *fakeStarter) {
	m.Helper()
	m.Setenv("SHELL", "/bin/sh")
	fake := newFake()
	h := startHolder(m.T, fake, 0)
	h.dir = m.dir
	return h.server(change...), fake
}

// startAgain checks what the only pane of the session starts and gets typed.
func (m machine) startAgain(command []string, typed string, change ...func(*Options)) (*testServer, *fakeTerm) {
	m.Helper()
	s, fake := m.start(change...)
	term := fake.next(m.T)
	c, _ := s.attach(80, 24)
	testutil.WaitFor(m, deadline, "the start", func() bool { return c.state().Panes[0].Status == api.StatusRunning })
	s.pane(c.state().Panes[0].ID).report([]byte("#")) // comes after whatever was typed
	term.waitInput(m.T, "#")
	if got := strings.TrimSuffix(term.typed(), "#"); got != typed || !slices.Equal(term.opts.Command, command) {
		m.Errorf("started %q with the input %q, want %q with %q", term.opts.Command, got, command, typed)
	}
	return s, term
}

func own(p pty.Process) pty.Process {
	p.Own = true
	return p
}

func TestFullScreenProgramAfterARestart(t *testing.T) {
	setting := func(value string) func(*Options) {
		k := newKeeper(t, "format: 1\nrestart_programs: "+value+"\n")
		return func(o *Options) { o.ConfigFile = k.config }
	}
	command, env := []string{"vim", "a b"}, []string{"KEY=secret-value"}
	for name, c := range map[string]struct {
		launch api.Launch
		job    pty.Process
		change func(*Options)
		want   string
	}{
		"typed into the shell": {api.Launch{}, editorJob, setting("true"), "vim 'a b'\r"},
		"the command":          {api.Launch{Command: command}, own(editorJob), setting("true"), "vim 'a b'\r"},
		"behind a wrapper":     {api.Launch{Command: []string{"./wrap"}}, own(editorJob), setting("true"), "vim 'a b'\r"},
		"switched off":         {api.Launch{}, editorJob, setting("false"), "vim 'a b'"},
		"unreadable setting":   {api.Launch{}, editorJob, setting("maybe"), "vim 'a b'"},
		"with variables":       {api.Launch{Command: command, Env: env}, own(editorJob), setting("true"), "vim 'a b'"},
		"shell with variables": {api.Launch{Env: env}, editorJob, setting("true"), "vim 'a b'"},
	} {
		t.Run(name, func(t *testing.T) {
			m := machine{t, t.TempDir()}
			s, fake := m.start()
			c0, _ := s.attach(80, 24)
			made := c0.space(c.launch)
			term := fake.next(t)
			term.front(c.job)
			term.say(t, altScreen)
			s.waitProgram(made.Pane, command...)
			s.stop()
			if got := savedState(m.dir); strings.Contains(got, "secret-value") {
				t.Errorf("saved %s", got)
			}
			s, _ = m.startAgain(nil, c.want, c.change)
			s.log.lacks(t, "vim")
			if strings.HasSuffix(c.want, "\r") {
				return
			}
			s.lookNow(made.Pane, false)
			s.stop() // what nobody has touched stays
			s, term = m.startAgain(nil, c.want, c.change)
			term.front(promptJob)
			c0, _ = s.attach(80, 24)
			c0.typeText(made.Pane, "x")
			s.lookNow(made.Pane, false)
			s.stop()
			rest := ""
			if len(c.launch.Command) > 0 {
				rest = c.want
			}
			m.startAgain(nil, rest, c.change)
		})
	}
}

func TestCommandAfterARestart(t *testing.T) {
	for name, c := range map[string]struct {
		command []string
		job     []pty.Process
		start   []string
		typed   string
	}{
		"command":           {command: []string{"./deploy", "it's"}, typed: `./deploy 'it'\''s'`},
		"script":            {command: []string{"sh", "-c", "make; vim x"}, job: []pty.Process{own(promptJob), editorJob}, typed: "sh -c 'make; vim x'"},
		"its own program":   {command: []string{"make", "deploy"}, job: []pty.Process{own(helperJob), editorJob}, typed: "make deploy"},
		"typed script":      {job: []pty.Process{{Name: "bash", Args: []string{"bash", "deploy.sh"}}, editorJob}},
		"typed program":     {job: []pty.Process{helperJob, editorJob}},
		"other machine":     {job: []pty.Process{{Name: "ssh", Args: []string{"ssh", "host", "./deploy"}}}},
		"agent":             {command: []string{"claude", "--flag"}},
		"typed agent":       {job: []pty.Process{{Name: "claude", Args: []string{"claude"}}}},
		"shell by its name": {command: []string{"fish", "-l"}, start: []string{"fish", "-l"}},
		"more than a line":  {command: []string{"sh", "-c", "a\nb"}},
	} {
		t.Run(name, func(t *testing.T) {
			if runtime.GOOS == "windows" {
				c.typed = strings.ReplaceAll(c.typed, `'\''`, "''")
			}
			m := machine{t, t.TempDir()}
			s, fake := m.start()
			cl, _ := s.attach(80, 24)
			made := cl.space(api.Launch{Command: c.command})
			term := fake.next(t)
			term.front(c.job...)
			term.say(t, altScreen)
			s.lookNow(made.Pane, true)
			if program, _ := s.pane(made.Pane).programNow(); program != nil {
				t.Errorf("%q counts as a full screen program", program)
			}
			s.stop()
			for range 2 {
				s, _ = m.startAgain(c.start, c.typed)
				s.stop()
			}
		})
	}
}

// What a program runs beside itself later says nothing about it, and a script
// that has shown another one is none.
func TestFullScreenProgramIsItsOwn(t *testing.T) {
	m := machine{t, t.TempDir()}
	s, fake := m.start()
	c, _ := s.attach(80, 24)
	pane := c.space(api.Launch{}).Pane
	term := fake.next(t)
	term.front(helperJob)
	term.say(t, "no other screen")
	s.lookNow(pane, false)
	if program, _ := s.pane(pane).programNow(); program != nil {
		t.Errorf("found %q", program)
	}
	term.front(editorJob)
	term.say(t, altScreen)
	s.waitProgram(pane, editorJob.Args...)
	term.front(editorJob, helperJob)
	s.lookNow(pane, true)
	if program, ended := s.pane(pane).programNow(); program == nil || ended {
		t.Errorf("lost: %q, %v", program, ended)
	}
	term.front(promptJob)
	term.say(t, mainScreen)
	s.lookNow(pane, false)
	if _, ended := s.pane(pane).programNow(); !ended {
		t.Error("the end is not seen")
	}
	s.stop()
	m.startAgain(nil, "")
}

func TestProgramThatEndsBeforeTheServer(t *testing.T) {
	m := machine{t, t.TempDir()}
	s, fake := m.start()
	c, _ := s.attach(80, 24)
	pane := c.space(api.Launch{}).Pane
	term := fake.next(t)
	term.front(editorJob)
	term.say(t, altScreen)
	s.waitProgram(pane, editorJob.Args...)
	term.front(promptJob)
	term.say(t, mainScreen)
	s.lookNow(pane, false)
	s.Interrupt()
	s.stop()
	s, term = m.startAgain(nil, "vim 'a b'\r")

	// Without a shutdown it is forgotten.
	term.front(editorJob)
	term.say(t, altScreen)
	s.lookNow(pane, true)
	term.front(promptJob)
	term.say(t, mainScreen)
	s.lookNow(pane, false)
	if _, ended := s.pane(pane).programNow(); !ended {
		t.Error("the end is not seen")
	}
	p := s.pane(pane)
	p.infoMu.Lock()
	p.front.end = p.front.end.Add(-settle)
	p.infoMu.Unlock()
	if got := p.saved(false, false).Program; got != nil {
		t.Errorf("%q is kept", got)
	}
}

// The shell may still be starting when a look comes, and then the server stops.
func TestTypedProgramHasNotEndedBeforeItStarts(t *testing.T) {
	m := machine{t, t.TempDir()}
	s, fake := m.start()
	c, _ := s.attach(80, 24)
	pane := c.space(api.Launch{}).Pane
	term := fake.next(t)
	term.front(editorJob)
	term.say(t, altScreen)
	s.waitProgram(pane, editorJob.Args...)
	s.stop()
	s, term = m.startAgain(nil, "vim 'a b'\r")
	term.front(promptJob)
	s.lookNow(pane, false)
	s.stop()

	// Once the user types, the shell in front means that it has ended.
	s, term = m.startAgain(nil, "vim 'a b'\r")
	term.front(promptJob)
	c, _ = s.attach(80, 24)
	c.typeText(pane, "x")
	s.lookNow(pane, false)
	s.stop()
	m.startAgain(nil, "")
}

func TestNextServerTypesNothing(t *testing.T) {
	m := machine{t, t.TempDir()}
	s, fake := m.start()
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{Command: []string{"./deploy"}})
	fake.next(t)
	s.stop()

	fake = newFake()
	h := startHolder(t, fake, 0)
	h.dir = m.dir
	s = h.server()
	term := fake.next(t)
	term.waitInput(t, "./deploy")
	c, _ = s.attach(80, 24)
	testutil.WaitFor(t, deadline, "the start", func() bool { return c.state().Panes[0].Status == api.StatusRunning })
	term.front(editorJob)
	term.say(t, altScreen)
	s.waitProgram(made.Pane, editorJob.Args...)
	s.leave()
	for range 2 {
		s = h.server()
		s.waitProgram(made.Pane, editorJob.Args...)
		s.lookNow(made.Pane, true)
		s.waitProgram(made.Pane, editorJob.Args...)
		s.leave()
	}
	if got := term.typed(); got != "./deploy" || len(fake.started) > 0 {
		t.Errorf("typed %q, %d more programs", got, len(fake.started))
	}
	s = h.server()
	s.waitProgram(made.Pane, editorJob.Args...)
	s.stop()
	m.startAgain(nil, "vim 'a b'\r")
}

func TestTypedLine(t *testing.T) {
	for _, c := range []struct {
		shell   string
		command []string
		want    string
		exact   bool
	}{
		{"bash", []string{"vim", "--x=a", "-o", "b/c.txt", "+3"}, "vim --x=a -o b/c.txt +3", true},
		{"zsh", []string{"/a b/vim", "it's", "$HOME", "", "=ls", "!!", "~"}, `'/a b/vim' 'it'\''s' '$HOME' '' '=ls' '!!' '~'`, true},
		{"sh", []string{"A=b", "%1"}, "'A=b' '%1'", true},
		{"fish", []string{"x", `a\b'c`}, `x 'a\\b\'c'`, true},
		{"nu", []string{"vim", "a.txt"}, "vim a.txt", true},
		{"nu", []string{"vim", "a b"}, "", false},
		{"pwsh", []string{`C:\Program Files\vim.exe`, `C:\a.txt`, "-a.b", "@x", "it's"}, `& 'C:\Program Files\vim.exe' C:\a.txt '-a.b' '@x' 'it''s'`, true},
		{"powershell", []string{"x", `say "a"`}, `x 'say "a"'`, false},
		{"pwsh", []string{"x", ""}, "x ''", false},
		{"pwsh", []string{"x", `a b\`}, `x 'a b\'`, false},
		{"cmd", []string{`C:\a b\x.exe`, "/c", "a&b"}, `"C:\a b\x.exe" "/c" "a&b"`, true},
		{"cmd", []string{"x", "%A%"}, "", false},
		{"sh", []string{"x", "a\nb"}, "", false},
		{"sh", []string{"x", "a\x1b[201~"}, "", false},
		{"sh", []string{"x", "a\u009b"}, "", false},
		{"sh", []string{"x", "\xff"}, "", false},
		{"sh", []string{"x", strings.Repeat("a", maxTyped)}, "", false},
	} {
		if got, exact := typedLine(c.command, c.shell); got != c.want || exact != c.exact {
			t.Errorf("%s %q: %s, %v, want %s, %v", c.shell, c.command, got, exact, c.want, c.exact)
		}
	}
}

func TestShellsThatOnlyWait(t *testing.T) {
	for command, want := range map[string]bool{
		"": true, "bash": true, "/bin/zsh -l -i": true, "pwsh.exe -NoLogo": true, "bash deploy.sh": false, "sh -c x": false,
		"pwsh -enc AAAA": false, "cmd /c x": false, "vim": false, "bash --rcfile": false,
	} {
		if got := plainShell(strings.Fields(command)); got != want {
			t.Errorf("%q: %v", command, got)
		}
	}
}

// A state from before programs were saved, and one that is broken, still load.
func TestEarlierStateOfAPane(t *testing.T) {
	for more, want := range map[string]string{
		"":                              "./deploy -x",
		`,"program":[""],"env":false`:   "./deploy -x",
		`,"program":["vim"]`:            "vim\r",
		`,"program":["vim"],"env":true`: "vim",
	} {
		dir := t.TempDir()
		data := `{"format":1,"data":{"session":{"id":"se_1","next_id":5,"spaces":[{"id":"sp_2","name":"one","tabs":[{"id":"tb_3",` +
			`"name":"","cols":80,"rows":24,"root":{"pane":{"id":"pn_4"}}}]}]},"panes":{"pn_4":{"command":["./deploy","-x"]` + more + `}}}}`
		if err := os.WriteFile(savedFile(dir), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		s, _ := machine{t, dir}.startAgain(nil, want)
		if notice := s.notice; notice != "" {
			t.Errorf("notice %q", notice)
		}
		s.stop()
	}
}

func savedFile(dir string) string { return filepath.Join(dir, "state.json") }

// The typed command waits in a real shell for enter.
func TestCommandOfARealPaneWaitsForEnter(t *testing.T) {
	quietShell(t)
	tr := track(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(envTracker, tr.addr)
	t.Setenv(envProgram, "echo")
	dir := t.TempDir()
	s := startSaved(t, pty.Native{}, dir, time.Hour)
	c, _ := s.attach(300, 24)
	pane := c.space(api.Launch{Command: []string{exe, "mark 1"}}).Pane
	c.waitScreen(pane, "ready.")
	s.stop()
	tr.waitLive(t, 0)

	s = startSaved(t, pty.Native{}, dir, time.Hour)
	c, _ = s.attach(300, 24)
	c.waitScreen(pane, "mark 1")
	tr.wantSeen(t, 1)
	c.typeText(pane, "\r")
	c.waitScreen(pane, "ready.")
	tr.wantSeen(t, 2)
	if screen := c.screen(pane); strings.Contains(screen, "got:") {
		t.Errorf("it ran before enter:\n%s", screen)
	}
}

func (tr *tracker) wantSeen(t *testing.T, n int) {
	t.Helper()
	tr.mu.Lock()
	defer tr.mu.Unlock()
	if tr.seen != n {
		t.Errorf("%d programs were started, want %d", tr.seen, n)
	}
}
