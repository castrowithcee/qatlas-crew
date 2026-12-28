package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// The tests in this package run qcrew as real processes. The program is the
// test binary itself: as a server, as a client and as a program in a pane.

const (
	// deadline bounds every wait. It is long because the machine may be busy.
	deadline = 60 * time.Second
	// lifetime ends helper processes that a broken test run has left behind.
	lifetime  = 5 * time.Minute
	envValue  = "QCREW_TEST_VALUE"
	envBroken = "QCREW_TEST_BROKEN_SERVER" // servers end at once
	// envInstalled names a file with the version of the program, as if it was installed.
	envInstalled = "QCREW_TEST_INSTALLED"
	envOpened    = "QCREW_TEST_OPENED" // a file that gets the version of each "session" command
	// envAgentTracker makes the program play an agent if it is called claude.
	envAgentTracker = "QCREW_TEST_AGENT_TRACKER"
)

func TestMain(m *testing.M) {
	if len(os.Args) < 2 {
		playNamedAgent()
		os.Exit(m.Run())
	}
	takeVersion()
	switch args := os.Args[2:]; os.Args[1] {
	case session.ServerCommand, "session", "test-terminal", "test-control", "test-qcrew", "test-machine", "test-remote", remote.LoginCommand:
		os.Exit(runRole(os.Args[1], args))
	case session.HolderCommand:
		os.Exit(RunHolder(args, os.Stderr))
	case WatchdogCommand:
		os.Exit(RunWatchdog())
	case "test-attach": // args[0] is where the process id goes
		if err := os.WriteFile(args[0], []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
			exitWith(err)
		}
		os.Exit(RunSession([]string{"attach"}, os.Stdout, os.Stderr))
	case "test-client":
		exitWith(playClient(args[0], args[1]))
	case "test-program":
		exitWith(playProgram(args[0]))
	case "test-answer", "test-agent":
		exitWith(map[string]func(string) error{"test-answer": playAnswer, "test-agent": playAgent}[os.Args[1]](args[0]))
	case "test-replay":
		exitWith(playRecording(args[0], args[1]))
	case "test-echo":
		exitWith(playEcho())
	case "test-foreign-server":
		exitWith(playForeignServer(args[0]))
	case "test-tick":
		exitWith(playTick(args[0]))
	case "test-words", "test-flood":
		exitWith(map[string]func() error{"test-words": playWords, "test-flood": playFlood}[os.Args[1]]())
	}
	_ = os.Unsetenv(envInPane) // the tests may run in a pane themselves
	os.Exit(m.Run())
}

// playNamedAgent ends the process as an agent if a test started it by the name
// of one, without arguments.
func playNamedAgent() {
	if t := os.Getenv(envAgentTracker); t != "" && filepath.Base(os.Args[0]) == "claude" {
		exitWith(playAgent(t))
	}
}

// runRole runs qcrew as the tests start it, also for those of other machines.
func runRole(role string, args []string) int {
	if role == "test-qcrew" { // qcrew on the other machine of the fake ssh
		role, args = args[0], args[1:]
	}
	switch role {
	case "test-control": // qcrew as a shell calls it
		return RunControl(args, os.Stdin, os.Stdout, os.Stderr)
	case "test-machine":
		return RunMachine(args, os.Stdin, os.Stdout, os.Stderr)
	case "test-remote":
		return RunRemote(args, os.Stdout, os.Stderr)
	case remote.BridgeCommand:
		return RunBridge(args, os.Stdin, os.Stdout, os.Stderr)
	case remote.LoginCommand:
		return remote.RunLogin(args, os.Stderr)
	case "version":
		fmt.Printf("qcrew %s (test)\n", buildinfo.Version)
		return 0
	}
	return runProgram(role, args)
}

func runProgram(command string, args []string) int {
	if command == "test-terminal" {
		return RunControl(append([]string{"terminal"}, args...), os.Stdin, os.Stdout, os.Stderr)
	}
	if command == "session" {
		noteOpened()
		return RunSession(args, os.Stdout, os.Stderr)
	}
	// On Windows the server can get its environment only now.
	if n := len(args); n > 1 && args[n-2] == session.EnvironmentFlag {
		if err := session.AdoptEnvironment(args[n-1]); err != nil {
			return fail(os.Stderr, err)
		}
		args = args[:n-2]
		takeVersion()
	}
	if os.Getenv(envBroken) != "" {
		return 1
	}
	return RunServer(args, os.Stderr)
}

func exitWith(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "test helper:", err)
		os.Exit(1)
	}
	os.Exit(0)
}

// playClient waits for a line of input, starts the session, opens a space
// with a program and then stays until it is killed.
func playClient(name, tracker string) error {
	if _, err := bufio.NewReader(os.Stdin).ReadString('\n'); err != nil {
		return err
	}
	layout, err := store.Home()
	if err != nil {
		return err
	}
	s, err := session.Open(layout, name)
	if err != nil {
		return err
	}
	conn, err := s.Start()
	if err != nil {
		return err
	}
	launch := api.Launch{Command: []string{os.Args[0], "test-program", tracker}}
	if err := call(conn, api.MethodSpaceCreate, api.SpaceCreate{Launch: launch}, nil); err != nil {
		return err
	}
	fmt.Println("ready")
	time.Sleep(lifetime)
	return nil
}

// call runs a method on a connection that gets no events or screens.
func call(conn *proto.Conn, method string, params, result any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	if err := conn.Send(&proto.Message{Kind: proto.KindRequest, ID: 1, Method: method, Params: raw}); err != nil {
		return err
	}
	in, err := conn.Recv()
	switch {
	case err != nil:
		return err
	case in.Message == nil:
		return fmt.Errorf("%s: got a screen", method)
	case in.Message.Error != nil:
		return in.Message.Error
	case result == nil:
		return nil
	}
	return json.Unmarshal(in.Message.Result, result)
}

// report is what a program in a pane tells the tracker about itself.
type report struct {
	Value, Dir string
	Service    string      // XPC_SERVICE_NAME, which launchd sets
	Mode       os.FileMode // of a new file, shows the umask
}

// playProgram reports to the tracker and then shows it in short intervals that
// it still runs. It ends with the tracker.
func playProgram(tracker string) error {
	conn, err := proto.Dial(tracker)
	if err != nil {
		return err
	}
	defer conn.Close()
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	mode, err := newFileMode(fmt.Sprintf("mode-%d", os.Getpid()))
	if err != nil {
		return err
	}
	fmt.Println("program up.")
	if err := json.NewEncoder(conn).Encode(report{os.Getenv(envValue), dir, os.Getenv("XPC_SERVICE_NAME"), mode}); err != nil {
		return err
	}
	for end := time.Now().Add(lifetime); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if _, err := conn.Write([]byte{'.'}); err != nil {
			return err
		}
	}
	return nil
}

func newFileMode(path string) (os.FileMode, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return 0, err
	}
	defer os.Remove(path)
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	return st.Mode().Perm(), nil
}

// tracker knows which test programs run.
type tracker struct {
	addr string

	mu      sync.Mutex
	reports []report
	live    int
	beats   int
}

func track(t *testing.T) *tracker {
	t.Helper()
	tr := &tracker{addr: fmt.Sprintf("qcrew-cli-test-%d-%d", os.Getpid(), time.Now().UnixNano())}
	if runtime.GOOS != "windows" {
		tr.addr = filepath.Join(shortDir(t), "t")
	}
	l, err := proto.Listen(tr.addr)
	if err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	go func() {
		for {
			rw, err := l.Accept()
			if err != nil {
				return
			}
			go func() { <-stop; rw.Close() }()
			go tr.follow(rw)
		}
	}()
	t.Cleanup(func() {
		close(stop)
		l.Close()
	})
	return tr
}

func (tr *tracker) follow(rw io.ReadWriteCloser) {
	defer rw.Close()
	in := bufio.NewReader(rw)
	line, err := in.ReadBytes('\n')
	var r report
	if err != nil || json.Unmarshal(line, &r) != nil {
		return
	}
	tr.note(func() { tr.live++; tr.reports = append(tr.reports, r) })
	defer tr.note(func() { tr.live-- })
	for {
		if _, err := in.ReadByte(); err != nil {
			return
		}
		tr.note(func() { tr.beats++ })
	}
}

func (tr *tracker) note(fn func()) {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	fn()
}

func (tr *tracker) waitLive(t *testing.T, n int) {
	t.Helper()
	testutil.WaitFor(t, deadline, fmt.Sprintf("%d live programs", n), func() (ok bool) {
		tr.note(func() { ok = tr.live == n })
		return ok
	})
}

// waitBeats waits until the programs have run on for a while.
func (tr *tracker) waitBeats(t *testing.T) {
	t.Helper()
	start := 0
	tr.note(func() { start = tr.beats })
	testutil.WaitFor(t, deadline, "the program to run on", func() (ok bool) {
		tr.note(func() { ok = tr.beats >= start+20 })
		return ok
	})
}

// shortDir returns a directory whose path leaves room for a socket.
func shortDir(t *testing.T) string {
	t.Helper()
	parent := ""
	if runtime.GOOS != "windows" {
		parent = "/tmp"
	}
	dir, err := os.MkdirTemp(parent, "qc")
	if err == nil {
		dir, err = filepath.EvalSymlinks(dir)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if !testutil.Wait(deadline, func() bool { return os.RemoveAll(dir) == nil }) {
			t.Errorf("cannot remove %s: a process still uses it", dir)
		}
	})
	return dir
}

// newHome gives the test a data directory and a home of its own. At the end no
// server and no holder may be left there.
func newHome(t *testing.T) store.Layout {
	t.Helper()
	dir := shortDir(t)
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	// Integrations must not reach the settings of the real agents.
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("QWEN_HOME", "")
	t.Setenv("KIMI_CODE_HOME", "")
	l := store.Layout{Root: filepath.Join(dir, "crew")}
	t.Setenv(store.EnvHome, l.Root)
	offline(t, l)
	// Whoever opens a session here has seen the welcome.
	if err := os.MkdirAll(l.State(), 0o700); err != nil || !l.Greet() {
		t.Fatal("the home cannot be marked as used: ", err)
	}
	t.Cleanup(func() {
		sessions, err := session.List(l)
		if err != nil {
			t.Error(err)
		}
		for _, s := range sessions {
			if s.Running {
				t.Errorf("session %s still runs", s.Name)
				kill(t, serverPID(t, l, s.Name))
			}
			if pid := holderPID(t, l); pid != 0 && !testutil.Wait(endTimeout, func() bool { return !testutil.Alive(pid) }) {
				t.Errorf("the holder of session %s still runs", s.Name)
				kill(t, pid)
			}
			if t.Failed() {
				t.Logf("log of %s without its clients:\n%s", s.Name, strings.Join(events(l, s.Name), "\n"))
			}
		}
	})
	return l
}

// offline writes the settings that keep the servers of the tests, which are
// real ones, away from the network.
func offline(t *testing.T, l store.Layout) {
	t.Helper()
	if err := os.MkdirAll(l.Root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(l.ConfigFile(), []byte("format: 1\nagent_rules_update: false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// stopSessions ends all sessions of another machine.
func stopSessions(t *testing.T, l store.Layout) {
	t.Helper()
	sessions, err := session.List(l)
	if err != nil {
		t.Error(err)
	}
	for _, one := range sessions {
		if s, err := session.Open(l, one.Name); err == nil && (one.Running || one.Orphaned) {
			if err := s.Stop(); err != nil {
				t.Log(err)
			}
		}
	}
}

// serverPID returns the process id of a running server, which it notes in its
// lock file.
func serverPID(t *testing.T, l store.Layout, name string) int {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(l.Run(), name+".lock"))
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	return pid
}

// holderPID returns the process id of a holder that runs or has run, 0 without
// one. It serves tests with one session.
func holderPID(t *testing.T, l store.Layout) int {
	t.Helper()
	locks, err := filepath.Glob(filepath.Join(l.Run(), "*.holder"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range locks {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && testutil.Alive(pid) {
			return pid
		}
	}
	return 0
}

func kill(t *testing.T, pid int) {
	t.Helper()
	p, err := os.FindProcess(pid)
	if err == nil {
		err = p.Kill()
	}
	if err != nil {
		t.Errorf("kill %d: %v", pid, err)
	}
	waitGone(t, pid)
}

func waitGone(t *testing.T, pid int) {
	t.Helper()
	testutil.WaitFor(t, deadline, fmt.Sprintf("the end of process %d", pid), func() bool { return !testutil.Alive(pid) })
}

// clientProcess is a process that starts a session, see playClient.
type clientProcess struct {
	t     *testing.T
	cmd   *exec.Cmd
	start io.WriteCloser
	out   *bufio.Reader
	err   bytes.Buffer
}

// startClient starts a client in its own working directory. It does nothing
// until release. change adjusts the command before that.
func startClient(t *testing.T, name string, tr *tracker, change ...func(*exec.Cmd)) *clientProcess {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	c := &clientProcess{t: t, cmd: exec.Command(exe, "test-client", name, tr.addr)}
	c.cmd.Dir = shortDir(t)
	for _, fn := range change {
		fn(c.cmd)
	}
	c.cmd.Stderr = &c.err
	if c.start, err = c.cmd.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	out, err := c.cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	c.out = bufio.NewReader(out)
	if err := c.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.kill)
	return c
}

func (c *clientProcess) release() {
	c.t.Helper()
	if _, err := io.WriteString(c.start, "\n"); err != nil {
		c.t.Error(err)
	}
}

func (c *clientProcess) waitReady() {
	c.t.Helper()
	line, _ := c.out.ReadString('\n') // ends with the client, which has a deadline of its own
	if strings.TrimSpace(line) != "ready" {
		c.kill()
		c.t.Fatalf("the client failed: %s%s", line, c.err.String())
	}
}

// kill ends the client the hard way. Its streams must end with it: the server
// must not have inherited them.
func (c *clientProcess) kill() {
	c.t.Helper()
	if c.cmd.ProcessState != nil {
		return
	}
	_ = c.cmd.Process.Kill()
	c.waitEnd()
}

func (c *clientProcess) waitEnd() {
	c.t.Helper()
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		_, _ = io.Copy(io.Discard, c.out)
		_ = c.cmd.Wait()
	}()
	select {
	case <-ended:
	case <-time.After(deadline):
		c.t.Fatal("the client or its streams are still in use")
	}
}

// qcrew runs a session command in this process.
func qcrew(t *testing.T, wantCode int, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if code := RunSession(args, &out, &out); code != wantCode {
		t.Fatalf("qcrew session %v = %d, want %d: %s", args, code, wantCode, out.String())
	}
	return out.String()
}

// machine runs "qcrew machine" without a terminal.
func machine(t *testing.T, wantCode int, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if code := RunMachine(args, strings.NewReader(""), &out, &out); code != wantCode {
		t.Fatalf("qcrew machine %v = %d, want %d: %s", args, code, wantCode, out.String())
	}
	return out.String()
}

func says(t *testing.T, got string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(got, part) {
			t.Errorf("got %q, want %q", got, part)
		}
	}
}

// startSession starts the server of a session without a client.
func startSession(t *testing.T, l store.Layout, name string) {
	t.Helper()
	s, err := session.Open(l, name)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := s.Start()
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
}

func connect(t *testing.T, l store.Layout, name string) *proto.Conn {
	t.Helper()
	s, err := session.Open(l, name)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := s.Connect()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func readLog(t *testing.T, l store.Layout, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(l.Logs(), name+".log"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// events returns the lines of the log of a session without those about clients
// that come and go. A test that asks often fills the log with them.
func events(l store.Layout, name string) (lines []string) {
	b, err := os.ReadFile(filepath.Join(l.Logs(), name+".log"))
	if err != nil {
		return []string{err.Error()}
	}
	for line := range strings.Lines(string(b)) {
		if !strings.Contains(line, `msg="client connected"`) && !strings.Contains(line, `msg="client disconnected"`) {
			lines = append(lines, strings.TrimSpace(line))
		}
	}
	return lines
}
