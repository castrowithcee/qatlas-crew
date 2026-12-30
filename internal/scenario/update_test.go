package scenario

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/testutil/testrelease"
)

const (
	oldVersion   = "v0.0.1"
	newVersion   = "v0.0.2"
	thirdVersion = "v0.0.3" // holds the program of newVersion

	// deadline bounds every wait. It is long because the machine may be busy.
	deadline = 2 * time.Minute
	// lifetime ends helper processes that a broken test run has left behind.
	lifetime = 10 * time.Minute
)

// TestMain lets the test binary be a program in a pane.
func TestMain(m *testing.M) {
	if len(os.Args) > 2 {
		switch os.Args[1] {
		case "test-tick":
			tick(os.Args[2])
		case "test-shell":
			testShell(os.Args[2])
		case "test-run":
			run(os.Args[2], os.Args[3:])
		}
	}
	code := m.Run()
	if buildDir != "" {
		_ = os.RemoveAll(buildDir)
	}
	os.Exit(code)
}

// tick notes in short intervals in a file that it still runs, and answers what is typed.
func tick(path string) {
	go func() {
		for in := bufio.NewScanner(os.Stdin); in.Scan(); {
			fmt.Printf("got [%s]\n", strings.TrimSpace(in.Text()))
		}
	}()
	for i, end := 1, time.Now().Add(lifetime); time.Now().Before(end); i++ {
		if os.WriteFile(path, fmt.Appendf(nil, "%d %d\n", os.Getpid(), i), 0o600) != nil {
			os.Exit(1)
		}
		time.Sleep(10 * time.Millisecond)
	}
	os.Exit(0)
}

// run runs a command in its terminal, notes the exit code in a file and stays, so that the pane does too.
func run(path string, args []string) {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	_ = cmd.Run()
	_ = os.WriteFile(path, fmt.Appendf(nil, "%d\n", cmd.ProcessState.ExitCode()), 0o600)
	time.Sleep(lifetime)
	os.Exit(0)
}

// buildDir holds the programs that updateDir has built, "" without any.
var buildDir string

// updateDir returns the folder with one folder for each version of qcrew that trusts the release server of the test.
// It builds them, once for all runs, unless they are given.
var updateDir = sync.OnceValues(func() (string, error) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		return "", err
	}
	if dir := os.Getenv("QCREW_UPDATE_DIR"); dir != "" { // relative to the module root
		return filepath.Join(root, filepath.FromSlash(dir)), nil
	}
	if buildDir, err = os.MkdirTemp("", "qcrew-scenario"); err != nil {
		return "", err
	}
	for _, version := range []string{oldVersion, newVersion} {
		cmd := exec.Command("go", "build", "-tags", "qcrew_update_test",
			"-ldflags", "-s -w -X github.com/castrowithcee/qatlas-crew/internal/buildinfo.Version="+version,
			"-o", filepath.Join(buildDir, version, filepath.Base(testrelease.Program())), "./cmd/qcrew")
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			return "", fmt.Errorf("build qcrew %s: %w\n%s", version, err, out)
		}
	}
	return buildDir, nil
})

func updateProgram(t *testing.T, version string) []byte {
	t.Helper()
	dir, err := updateDir()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, version, filepath.Base(testrelease.Program())))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// machine is a throwaway account in which the installer has installed qcrew.
type machine struct {
	t       *testing.T
	root    string
	server  *testrelease.Server
	env     []string
	seen    []process // all of them
	tickPID int       // of the program that has to go on
	pane    string    // where it runs
}

// process is one that ran at a time. The system may give its id to another one later.
type process struct {
	pid int
	at  time.Time
}

func (p process) alive() bool { return testutil.AliveSince(p.pid, p.at) }

// logged reads the time and the id of a process from a line it has logged.
func (m *machine) logged(at, pid []byte) process {
	m.t.Helper()
	t, err := time.Parse(time.RFC3339, string(at))
	if err != nil {
		m.t.Fatal(err)
	}
	n, err := strconv.Atoi(string(pid))
	if err != nil {
		m.t.Fatal(err)
	}
	return process{n, t.UTC()} // in UTC two of the same line are equal
}

// wantAllEnded checks that no process seen so far is left.
func (m *machine) wantAllEnded() {
	m.t.Helper()
	for _, p := range m.seen {
		testutil.WaitFor(m.t, deadline, fmt.Sprintf("the end of process %d", p.pid), func() bool { return !p.alive() })
	}
}

func newMachine(t *testing.T, program []byte) *machine {
	t.Helper()
	parent := ""
	if runtime.GOOS != "windows" {
		parent = "/tmp" // the path of a socket must be short
	}
	root, err := os.MkdirTemp(parent, "qc")
	if err == nil {
		root, err = filepath.EvalSymlinks(root)
	}
	if err != nil {
		t.Fatal(err)
	}
	m := &machine{t: t, root: root, server: testrelease.New(t)}
	t.Cleanup(func() {
		if !testutil.Wait(deadline, func() bool { return os.RemoveAll(root) == nil }) {
			t.Errorf("cannot remove %s: a process still uses it", root)
		}
	})
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(kv), "QCREW_") {
			m.env = append(m.env, kv)
		}
	}
	m.env = append(m.env, "HOME="+root, "USERPROFILE="+root, "QCREW_HOME="+filepath.Join(root, "crew"),
		"QCREW_UPDATE_TEST_API="+m.server.API(), "QCREW_UPDATE_TEST_KEY="+m.server.Key())
	files := testrelease.Files(oldVersion)
	files[testrelease.Program()] = program
	for name, body := range files {
		m.write(filepath.Join("prefix", filepath.FromSlash(name)), body)
	}
	m.write("crew/config.yaml", []byte("format: 1\nagent_rules_update: false\nallow_nested: true\nkeys:\n  update: prefix+u\n  detach: prefix+q\n  cycle_area: prefix+a\n")) // no network
	return m
}

func (m *machine) write(name string, body []byte) {
	m.t.Helper()
	path := filepath.Join(m.root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		m.t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o755); err != nil {
		m.t.Fatal(err)
	}
}

func (m *machine) program() string {
	return filepath.Join(m.root, "prefix", filepath.FromSlash(testrelease.Program()))
}

// qcrew runs the installed program and returns what it prints.
func (m *machine) qcrew(wantCode int, args ...string) string {
	m.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), deadline)
	defer cancel()
	cmd := exec.CommandContext(ctx, m.program(), args...)
	cmd.Env, cmd.Dir = m.env, m.root
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) || cmd.ProcessState.ExitCode() != wantCode {
		m.t.Fatalf("qcrew %v: %v, want exit code %d\n%s", args, err, wantCode, out.String())
	}
	return out.String()
}

// startServer starts the server of the default session as a child of the test.
func (m *machine) startServer() {
	m.t.Helper()
	cmd := exec.Command(m.program(), "server", "default")
	cmd.Env, cmd.Dir = m.env, m.root
	if err := cmd.Start(); err != nil {
		m.t.Fatal(err)
	}
	go func() { _ = cmd.Wait() }()
	m.seen = append(m.seen, process{cmd.Process.Pid, time.Now()})
	testutil.WaitFor(m.t, deadline, "the server", func() bool {
		return strings.Contains(m.qcrew(0, "session", "list"), "running")
	})
}

var (
	serving = regexp.MustCompile(`time=(\S+) level=INFO msg=serving pid=(\d+) version=(\S+)`)
	holding = regexp.MustCompile(`time=(\S+) level=INFO msg=holding pid=(\d+) `)
)

// serverNow returns the process and the version of the server that started last, and the number of holders so far.
func (m *machine) serverNow() (server process, version string, holders int) {
	m.t.Helper()
	log, err := os.ReadFile(filepath.Join(m.root, "crew", "logs", "default.log"))
	if err != nil {
		m.t.Fatal(err)
	}
	all := serving.FindAllSubmatch(log, -1)
	if len(all) == 0 {
		m.t.Fatalf("no server in the log:\n%s", log)
	}
	last := all[len(all)-1]
	server = m.logged(last[1], last[2])
	held := holding.FindAllSubmatch(log, -1)
	for _, h := range held {
		m.seen = append(m.seen, m.logged(h[1], h[2]))
	}
	m.seen = append(m.seen, server)
	return server, string(last[3]), len(held)
}

// openPane runs this test binary with args in a space of its own and returns the pane.
func (m *machine) openPane(args ...string) string {
	m.t.Helper()
	exe, err := os.Executable()
	if err != nil {
		m.t.Fatal(err)
	}
	out := m.qcrew(0, append([]string{"space", "create", "--output", "json", "--", exe}, args...)...)
	var made struct{ Pane string }
	if err := json.Unmarshal([]byte(out), &made); err != nil || made.Pane == "" {
		m.t.Fatalf("%v: %s", err, out)
	}
	return made.Pane
}

func (m *machine) ticks() (pid, count int) {
	b, _ := os.ReadFile(filepath.Join(m.root, "tick")) // empty while it is written
	_, _ = fmt.Sscan(string(b), &pid, &count)
	return pid, count
}

// wantProgramGoesOn checks that the program in the pane is the same process, runs on and gets what is typed.
func (m *machine) wantProgramGoesOn(word string) {
	m.t.Helper()
	start := 0
	testutil.WaitFor(m.t, deadline, "the program", func() bool { _, start = m.ticks(); return start > 0 })
	testutil.WaitFor(m.t, deadline, "the program to go on", func() bool {
		pid, count := m.ticks()
		if pid != 0 && pid != m.tickPID {
			m.t.Fatalf("the program is process %d, not %d", pid, m.tickPID)
		}
		return count > start+20
	})
	m.qcrew(0, "pane", "send", m.pane, word, "--enter")
	m.qcrew(0, "pane", "wait", m.pane, "--regex", `got \[`+word+`\]`, "--timeout", deadline.String())
}

// wantServer checks the version of the server, and that it is another process than before.
func (m *machine) wantServer(version string, before process) process {
	m.t.Helper()
	var now process
	var holders int
	var got string
	// What a server logs can take a moment to show.
	testutil.WaitFor(m.t, deadline, "the new server in the log", func() bool {
		now, got, holders = m.serverNow()
		return now != before
	})
	if got != version || holders != 1 {
		m.t.Errorf("the server is %s in process %d (before: %d) with %d holders, want %s and one", got, now.pid, before.pid, holders, version)
	}
	testutil.WaitFor(m.t, deadline, "the end of the old server", func() bool { return !before.alive() })
	return now
}

// A program in a session goes on through updates that fail, one that is started in a pane and one from outside.
func TestUpdateKeepsPrograms(t *testing.T) {
	before, after := updateProgram(t, oldVersion), updateProgram(t, newVersion)
	m := newMachine(t, before)
	m.startServer()
	t.Cleanup(func() {
		if t.Failed() {
			log, _ := os.ReadFile(filepath.Join(m.root, "crew", "logs", "default.log"))
			t.Logf("log:\n%s", log)
			m.qcrew(0, "session", "stop")
		}
	})
	m.pane = m.openPane("test-tick", filepath.Join(m.root, "tick"))
	testutil.WaitFor(t, deadline, "the program", func() bool { m.tickPID, _ = m.ticks(); return m.tickPID != 0 })
	m.seen = append(m.seen, process{m.tickPID, time.Now()})
	m.wantProgramGoesOn("before")
	server, _, _ := m.serverNow()

	m.failingUpdates(before, after)
	if now, version, _ := m.serverNow(); now != server || version != oldVersion {
		t.Errorf("a failed update changed the server to %s in process %d", version, now.pid)
	}
	m.wantProgramGoesOn("failed")

	m.server.Publish(newVersion, after)
	if out := m.qcrew(0, "update", "--check"); !strings.Contains(out, newVersion) {
		t.Errorf("check: %s", out)
	}
	var check struct {
		Latest           string
		Newer, Installed bool
	}
	out := m.qcrew(0, "update", "--check", "--output", "json")
	if err := json.Unmarshal([]byte(out), &check); err != nil || check.Latest != newVersion || !check.Newer || check.Installed {
		t.Errorf("check as JSON: %v, %s", err, out)
	}
	m.updateInPane()
	server = m.wantServer(newVersion, server)
	m.wantProgramGoesOn("first")

	// The holder is still of the first version, and on Windows keeps its file in use.
	m.server.Publish(thirdVersion, after)
	if out := m.qcrew(0, "update", "--yes"); !strings.Contains(out, `Session "default" restarted`) {
		t.Errorf("update: %s", out)
	}
	m.wantServer(newVersion, server)
	m.wantProgramGoesOn("second")

	server, _, _ = m.serverNow()
	m.updateFromInterface(after)
	m.wantServer(newVersion, server)
	m.wantProgramGoesOn("third")

	server, _, _ = m.serverNow()
	m.updateWhenItStarts(after)
	m.wantServer(newVersion, server)
	m.wantProgramGoesOn("fourth")

	m.wantNothingLeft()
}

func (m *machine) failingUpdates(before, after []byte) {
	m.t.Helper()
	tests := map[string]func(map[string][]byte){
		"404":            func(a map[string][]byte) { a[testrelease.Archive(newVersion)] = nil },
		"verify release": func(a map[string][]byte) { a[testrelease.Checksums] = append(a[testrelease.Checksums], '\n') },
		"checksum": func(a map[string][]byte) {
			a[testrelease.Archive(newVersion)] = append(a[testrelease.Archive(newVersion)], 0)
		},
	}
	for want, spoil := range tests {
		m.server.Publish(newVersion, after, spoil)
		if out := m.qcrew(1, "update", "--yes"); !strings.Contains(out, want) || !strings.Contains(out, "still version "+oldVersion) {
			m.t.Errorf("want %q: %s", want, out)
		}
	}
	m.server.Publish(newVersion, []byte("nothing that runs"))
	if out := m.qcrew(1, "update", "--yes"); !strings.Contains(out, "does not run on this machine") {
		m.t.Errorf("a program that does not run: %s", out)
	}
	if b, err := os.ReadFile(m.program()); err != nil || !bytes.Equal(b, before) {
		m.t.Errorf("a failed update changed the program: %v", err)
	}
	if out := m.qcrew(0, "version"); !strings.Contains(out, oldVersion) {
		m.t.Errorf("the installed program is %s", out)
	}
}

// updateInPane updates in a pane of the session whose server is replaced, and answers the question.
func (m *machine) updateInPane() {
	m.t.Helper()
	done := filepath.Join(m.root, "done")
	pane := m.openPane("test-run", done, m.program(), "update")
	m.qcrew(0, "pane", "wait", pane, "--regex", `\[y/N\]`, "--timeout", deadline.String())
	m.qcrew(0, "pane", "send", pane, "y", "--enter")
	code := ""
	testutil.WaitFor(m.t, deadline, "the end of the update", func() bool {
		b, _ := os.ReadFile(done)
		code = strings.TrimSpace(string(b))
		return code != ""
	})
	out := m.qcrew(0, "pane", "read", pane, "--source", "history")
	if code != "0" || !strings.Contains(out, "Installed qcrew "+newVersion) || !strings.Contains(out, `Session "default" restarted`) {
		m.t.Errorf("the update in a pane ended with %s:\n%s", code, out)
	}
	m.qcrew(0, "pane", "close", pane) // a server that restores it would run the update again
	if out := m.qcrew(0, "version"); !strings.Contains(out, newVersion) {
		m.t.Errorf("the installed program is %s", out)
	}
}

// updateFromInterface updates from a client in a pane, first without and then with success. The client comes back
// each time, and the server of its session is replaced only by the update that works.
func (m *machine) updateFromInterface(after []byte) {
	m.t.Helper()
	const hint = "(Menu ↑|↑ switch)"
	m.server.Publish("v0.0.4", []byte("nothing that runs"))
	done := filepath.Join(m.root, "detached")
	pane := m.openPane("test-run", done, m.program(), "session", "attach", "ui")
	shows := func(regex string) {
		m.t.Helper()
		m.qcrew(0, "pane", "wait", pane, "--regex", regex, "--timeout", deadline.String())
	}
	press := func(keys ...string) { m.t.Helper(); m.qcrew(0, append([]string{"pane", "keys", pane}, keys...)...) }

	shows(hint)
	press("ctrl+b", "u")
	shows(`0\.0\.4, you have`) // without news, which the update does not need
	press("enter")
	shows("does not run on this machine")
	shows("Press Enter to return")
	press("enter")
	shows(hint)
	if n := m.servers("ui"); n != 1 {
		m.t.Errorf("%d servers after a failed update", n)
	}

	m.server.Publish("v0.0.5", after, func(assets map[string][]byte) {
		assets["news.md"] = []byte("## v0.0.5\n\n- News of the scenario\n")
	})
	press("ctrl+b", "u")
	shows("News of the scenario")
	press("enter")
	testutil.WaitFor(m.t, deadline, "the new server", func() bool { return m.servers("ui") == 2 })
	shows(hint) // the client is back
	press("ctrl+b", "q")
	testutil.WaitFor(m.t, deadline, "the end of the client", func() bool {
		b, _ := os.ReadFile(done)
		return strings.TrimSpace(string(b)) == "0"
	})
	// A server that restores the pane later would have the client typed in it.
	m.qcrew(0, "pane", "close", pane)
	m.qcrew(0, "session", "stop", "ui")
}

// updateWhenItStarts opens a session with automatic updates, first without and then with success.
func (m *machine) updateWhenItStarts(after []byte) {
	m.t.Helper()
	settings, err := os.ReadFile(filepath.Join(m.root, "crew", "config.yaml"))
	if err != nil {
		m.t.Fatal(err)
	}
	m.write("crew/config.yaml", append(slices.Clone(settings), "update_auto: true\n"...))
	defer m.write("crew/config.yaml", settings)
	server, _, _ := m.serverNow()
	for i, step := range []struct {
		version string
		program []byte
		shows   string
	}{{"v0.0.6", []byte("nothing that runs"), `Updating to v0\.0\.6 failed`}, {"v0.0.7", after, `(Menu ↑|↑ switch)`}} {
		m.server.Publish(step.version, step.program)
		if err := os.Remove(filepath.Join(m.root, "crew", "cache", "update.json")); err != nil { // else it is not asked again yet
			m.t.Fatal(err)
		}
		done := filepath.Join(m.root, fmt.Sprintf("started%d", i))
		pane := m.openPane("test-run", done, m.program(), "session", "attach", "auto")
		if i > 0 { // the server that is replaced takes the wait below with it
			testutil.WaitFor(m.t, deadline, "the new server", func() bool { now, _, _ := m.serverNow(); return now != server })
		}
		m.qcrew(0, "pane", "wait", pane, "--regex", step.shows, "--timeout", deadline.String())
		if now, _, _ := m.serverNow(); i == 0 && now != server {
			m.t.Error("a failed update replaced the server")
		}
		m.qcrew(0, "pane", "keys", pane, "ctrl+b", "q")
		testutil.WaitFor(m.t, deadline, "the end of the client", func() bool {
			b, _ := os.ReadFile(done)
			return strings.TrimSpace(string(b)) == "0"
		})
		m.qcrew(0, "pane", "close", pane)
	}
	m.servers("auto")
	m.qcrew(0, "session", "stop", "auto")
}

// servers returns how many servers the session has had, and notes their processes and those of its holders.
func (m *machine) servers(session string) int {
	m.t.Helper()
	log, err := os.ReadFile(filepath.Join(m.root, "crew", "logs", session+".log"))
	if err != nil {
		m.t.Fatal(err)
	}
	all := serving.FindAllSubmatch(log, -1)
	for _, found := range append(holding.FindAllSubmatch(log, -1), all...) {
		m.seen = append(m.seen, m.logged(found[1], found[2]))
	}
	return len(all)
}

// wantNothingLeft stops the session and checks that no process and no file of an older version is left.
func (m *machine) wantNothingLeft() {
	m.t.Helper()
	stop := func() {
		m.t.Helper()
		m.qcrew(0, "session", "stop")
		m.wantAllEnded()
	}
	stop()
	bin := func() (names []string) {
		entries, err := os.ReadDir(filepath.Dir(m.program()))
		if err != nil {
			m.t.Fatal(err)
		}
		for _, e := range entries {
			names = append(names, e.Name())
		}
		return names
	}
	if runtime.GOOS == "windows" && len(bin()) < 2 {
		m.t.Error("the holder did not keep its program in use, so this test shows nothing about its removal")
	}
	m.startServer() // cleans up, and so does an update
	testutil.WaitFor(m.t, deadline, "the end of the programs before", func() bool {
		m.qcrew(0, "update", "--check")
		return slices.Equal(bin(), []string{filepath.Base(m.program())})
	})
	m.serverNow()
	stop()
}
