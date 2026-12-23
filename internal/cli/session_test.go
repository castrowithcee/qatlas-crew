package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

func TestNoSessionInsideAPane(t *testing.T) {
	l := newHome(t)
	t.Setenv(envInPane, "1")
	const refused = "a pane of qcrew"
	if got := qcrew(t, 1, "attach"); !strings.Contains(got, refused) {
		t.Errorf("got %q", got)
	}
	if got := qcrew(t, 0, "list"); !strings.Contains(got, "No sessions.") {
		t.Errorf("a server was started: %q", got)
	}
	allowNested(t, l)
	if got := qcrew(t, 1, "attach"); strings.Contains(got, refused) || !strings.Contains(got, "only be opened in a terminal") {
		t.Errorf("allowed, but got %q", got)
	}
}

// allowNested adds the setting to those of newHome.
func allowNested(t *testing.T, l store.Layout) {
	t.Helper()
	b, err := os.ReadFile(l.ConfigFile())
	if err == nil {
		err = os.WriteFile(l.ConfigFile(), append(b, "allow_nested: true\n"...), 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestSessionCommands(t *testing.T) {
	l := newHome(t)
	if err := os.RemoveAll(l.Root); err != nil { // only the settings of newHome
		t.Fatal(err)
	}
	want := func(got, part string) {
		t.Helper()
		if !strings.Contains(got, part) {
			t.Errorf("got %q, want %q", got, part)
		}
	}
	want(qcrew(t, 0, "list"), "No sessions.")
	want(qcrew(t, 1, "stop"), "no such session")
	want(qcrew(t, 1, "attach", "../x"), "invalid session name")
	want(qcrew(t, 1, "attach"), "only be opened in a terminal")
	want(qcrew(t, 2, "delete"), "usage")
	if _, err := os.Stat(l.Root); err == nil {
		t.Error("a command that starts nothing created the data directory")
	}
	offline(t, l)

	startSession(t, l, "default")
	pid := serverPID(t, l, "default")
	startSession(t, l, "default")
	if got := serverPID(t, l, "default"); got != pid {
		t.Errorf("the second start made server %d next to %d", got, pid)
	}
	startSession(t, l, "Other-1")
	want(qcrew(t, 1, "delete", "default"), "stop it first")
	want(qcrew(t, 0, "stop"), "stopped")
	waitGone(t, pid)
	want(qcrew(t, 1, "stop"), "not running")
	want(qcrew(t, 0, "list"), "NAME     STATE\nOther-1  running\ndefault  stopped\n")

	qcrew(t, 0, "delete", "default")
	want(qcrew(t, 0, "list"), "NAME     STATE\nOther-1  running\n")
	qcrew(t, 0, "stop", "Other-1")
	qcrew(t, 0, "delete", "Other-1")
	for _, dir := range l.Dirs()[1:] {
		filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				t.Errorf("%s is left", path)
			}
			return err
		})
	}
}

func TestProgramOutlivesItsClient(t *testing.T) {
	l, tr := newHome(t), track(t)
	secret := "only-for-the-program ü"
	c := startClient(t, "work", tr, withValue(secret))
	c.release()
	c.waitReady()
	tr.waitLive(t, 1)
	pid := serverPID(t, l, "work")

	c.kill()
	tr.waitBeats(t)
	if err := os.RemoveAll(c.cmd.Dir); err != nil {
		t.Errorf("the directory of the client is in use: %v", err)
	}
	checkReport(t, tr, secret)
	waitScreen(t, l, "work", "program up.")

	qcrew(t, 0, "stop", "work")
	waitGone(t, pid)
	tr.waitLive(t, 0)
	checkLog(t, l, "work", secret, "program up")
}

func withValue(v string) func(*exec.Cmd) {
	return func(cmd *exec.Cmd) { cmd.Env = append(os.Environ(), envValue+"="+v) }
}

func checkReport(t *testing.T, tr *tracker, value string) {
	t.Helper()
	tr.note(func() {
		if len(tr.reports) != 1 {
			t.Fatalf("got %d reports", len(tr.reports))
		}
		r := tr.reports[0]
		if r.Value != value {
			t.Errorf("the program got the value %q, want %q", r.Value, value)
		}
		home, err := os.Stat(os.Getenv("HOME"))
		if err != nil {
			t.Fatal(err)
		}
		if dir, err := os.Stat(r.Dir); err != nil || !os.SameFile(home, dir) {
			t.Errorf("the program started in %s, not in the home directory", r.Dir)
		}
	})
}

func checkLog(t *testing.T, l store.Layout, name string, secrets ...string) {
	t.Helper()
	log := readLog(t, l, name)
	for _, s := range secrets {
		if strings.Contains(log, s) {
			t.Errorf("the log holds %q", s)
		}
	}
	if n := strings.Count(log, "msg=serving"); n != 1 {
		t.Errorf("%d servers have served", n)
	}
	if !strings.Contains(log, "msg=stopped") {
		t.Error("the server did not stop in order")
	}
	st, err := os.Stat(filepath.Join(l.Logs(), name+".log"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("the log has mode %v", st.Mode())
	}
}

// waitScreen attaches to the session until the pane in view shows text.
func waitScreen(t *testing.T, l store.Layout, name, text string) {
	t.Helper()
	conn := connect(t, l, name)
	limit := time.AfterFunc(deadline, func() { conn.Close() })
	defer limit.Stop()
	if err := call(conn, api.MethodClientAttach, api.Size{Cols: 80, Rows: 24}, nil); err != nil {
		t.Fatal(err)
	}
	for {
		in, err := conn.Recv()
		if err != nil {
			t.Fatal(err)
		}
		if in.Screen == nil {
			continue
		}
		var b strings.Builder
		for _, c := range in.Screen.Cells {
			if c.Text == "" {
				c.Text = " "
			}
			b.WriteString(c.Text)
		}
		if strings.Contains(b.String(), text) {
			return
		}
	}
}

func TestConcurrentStartsShareOneServer(t *testing.T) {
	const n = 4
	l, tr := newHome(t), track(t)
	var clients []*clientProcess
	for range n {
		clients = append(clients, startClient(t, "race", tr))
	}
	for _, c := range clients {
		c.release()
	}
	for _, c := range clients {
		c.waitReady()
	}
	tr.waitLive(t, n)
	var st api.State
	if err := call(connect(t, l, "race"), api.MethodStateGet, nil, &st); err != nil {
		t.Fatal(err)
	}
	if len(st.Spaces) != n {
		t.Errorf("the server has %d spaces, want %d", len(st.Spaces), n)
	}
	for _, c := range clients {
		c.kill()
	}
	pid := serverPID(t, l, "race")
	qcrew(t, 0, "stop", "race")
	waitGone(t, pid)
	tr.waitLive(t, 0)
	checkLog(t, l, "race")
}

func TestStartAfterACrash(t *testing.T) {
	l, tr := newHome(t), track(t)
	c := startClient(t, session.Default, tr)
	c.release()
	c.waitReady()
	tr.waitLive(t, 1)
	first := serverPID(t, l, session.Default)
	kill(t, first)
	if got := qcrew(t, 0, "list"); !strings.Contains(got, "interrupted") {
		t.Errorf("after the crash: %s", got)
	}
	for range 3 { // also right after an orderly stop
		startSession(t, l, session.Default)
		if pid := serverPID(t, l, session.Default); pid == first {
			t.Error("the server is not a new one")
		}
		qcrew(t, 0, "stop")
	}
}

func TestFailedStartNamesTheLog(t *testing.T) {
	l := newHome(t)
	if err := l.Ensure(); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(l.Run(), "x.lock"), 0o700); err != nil { // cannot be locked by a server
		t.Fatal(err)
	}
	s, err := session.Open(l, "x")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Start()
	if err == nil {
		t.Fatal("started")
	}
	got := err.Error()
	if log := filepath.Join(l.Logs(), "x.log"); !strings.Contains(got, "could not start. See "+log) {
		t.Errorf("got %q", got)
	}
	if log := readLog(t, l, "x"); !strings.Contains(log, "x.lock") {
		t.Errorf("the log does not tell why:\n%s", log)
	}
}
