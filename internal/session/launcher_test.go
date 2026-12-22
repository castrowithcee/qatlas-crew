package session

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

const (
	deadline  = 60 * time.Second // long because the machine may be busy
	testValue = "QCREW_TEST_VALUE"
	// failValue makes the server fail.
	failValue = "fail"
)

// TestMain also makes the test binary a launcher and a server, which stands in
// for the real one: this package must not depend on it.
func TestMain(m *testing.M) {
	if len(os.Args) < 3 || os.Args[1] != ServerCommand {
		os.Exit(m.Run())
	}
	var err error
	if args := os.Args[2:]; len(args) == 3 && args[1] == LauncherFlag {
		err = RunLauncher(args[0], args[2])
	} else {
		err = playServer(args[0])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "test helper:", err)
		os.Exit(1)
	}
	os.Exit(0)
}

// playServer tells clients the test value and stops at the first request.
func playServer(name string) error {
	time.AfterFunc(5*time.Minute, func() { os.Exit(1) }) // a broken test run has left it behind
	value := os.Getenv(testValue)
	if value == failValue {
		return errors.New("told to fail")
	}
	l, err := store.Home()
	if err != nil {
		return err
	}
	s, err := Open(l, name)
	if err != nil {
		return err
	}
	return s.Host(func(l proto.Listener, _ *slog.Logger) error {
		for {
			rw, err := l.Accept()
			if err != nil {
				return err
			}
			conn, err := proto.ServerHandshake(rw, proto.Hello{
				Version: proto.Version, MinVersion: proto.MinVersion, Program: value,
			})
			if err == nil {
				_, err = conn.Recv()
			}
			_ = rw.Close()
			if err == nil {
				return nil
			}
		}
	})
}

// runLauncher starts a launcher that knows nothing but the address of the
// client, as if a service had started it.
func runLauncher(t *testing.T, name, addr string) *process {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, ServerCommand, name, LauncherFlag, addr)
	cmd.Env = []string{"QCREW_FROM_SERVICE=1"}
	if root, ok := os.LookupEnv("SystemRoot"); ok {
		cmd.Env = append(cmd.Env, "SystemRoot="+root)
	}
	p, err := startProcess(cmd)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.kill(); waitEnded(t, p) })
	return p
}

func waitEnded(t *testing.T, p *process) {
	t.Helper()
	select {
	case <-p.ended:
	case <-time.After(deadline):
		t.Fatalf("process %d still runs", p.pid)
	}
}

func channelAddr(t *testing.T, s *Session) string {
	if runtime.GOOS == "windows" {
		return fmt.Sprintf("qcrew-session-test-%d-%d", os.Getpid(), time.Now().UnixNano())
	}
	return filepath.Join(s.layout.Root, "env")
}

// launchForTest starts the server of s through a launcher.
func launchForTest(t *testing.T, s *Session, value string) (server, launcher *process) {
	t.Helper()
	addr := channelAddr(t, s)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	launcher = runLauncher(t, s.name, addr)
	env := setEnv(setEnv(os.Environ(), store.EnvHome, s.layout.Root), testValue, value)
	server, err = askLauncher(l, env, time.Now().Add(deadline))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		server.kill()
		server.letGo()
		waitEnded(t, launcher)
		waitNoServer(t, s)
	})
	return server, launcher
}

// waitNoServer relies on the lock, which lasts as long as the server process.
func waitNoServer(t *testing.T, s *Session) {
	t.Helper()
	testutil.WaitFor(t, deadline, "the end of the server", func() bool {
		running, err := isLocked(s.lockFile())
		return err == nil && !running
	})
}

func TestLauncherLeavesTheServerBehind(t *testing.T) {
	s := testSession(t, "launched")
	value := "ä=1\t\n<&>"
	server, launcher := launchForTest(t, s, value)
	var conn *proto.Conn
	testutil.WaitFor(t, deadline, "the server", func() (ok bool) {
		c, err := s.dial(time.Now().Add(deadline), nil)
		conn = c
		return err == nil
	})
	if got := conn.Agreed().Peer; got != value {
		t.Errorf("the server got the value %q", got)
	}
	conn.Close()
	if pid := readPID(s.lockFile()); pid != server.pid {
		t.Errorf("the launcher told process %d, the server is %d", server.pid, pid)
	}
	server.letGo()
	waitEnded(t, launcher)
	if !launcher.ok {
		t.Error("the launcher failed")
	}
	if err := s.Stop(); err != nil {
		t.Errorf("the server did not outlive the launcher: %v", err)
	}
}

func TestLauncherReportsTheEndOfTheServer(t *testing.T) {
	server, launcher := launchForTest(t, testSession(t, "failing"), failValue)
	waitEnded(t, server)
	if server.ok {
		t.Error("a failed server counts as a good one")
	}
	server.letGo()
	waitEnded(t, launcher)

	s := testSession(t, "killed")
	server, launcher = launchForTest(t, s, "")
	server.kill()
	waitEnded(t, server)
	server.letGo()
	waitEnded(t, launcher)
}

// The client has then started a server without it.
func TestLateLauncherStartsNothing(t *testing.T) {
	s := testSession(t, "late")
	addr := channelAddr(t, s)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := askLauncher(l, os.Environ(), time.Now()); !errors.Is(err, errNoLauncher) {
		t.Errorf("askLauncher = %v", err)
	}
	launcher := runLauncher(t, s.name, addr)
	waitEnded(t, launcher)
	if launcher.ok {
		t.Error("the launcher found a client")
	}
	if _, err := os.Stat(s.LogFile()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a server was started: %v", err)
	}
}

func TestJobFile(t *testing.T) {
	got, err := jobFile("label.1", []string{"/opt/q<c>", ServerCommand, `a&"b"`}, 0o027)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"<key>Label</key>\n<string>label.1</string>",
		"<array>\n<string>/opt/q&lt;c&gt;</string>\n<string>server</string>\n<string>a&amp;&quot;b&quot;</string>\n</array>",
		"<key>KeepAlive</key>\n<false/>",
		"<key>AbandonProcessGroup</key>\n<true/>",
		"<key>Umask</key>\n<integer>23</integer>",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the job lacks %s:\n%s", want, got)
		}
	}
	if strings.Contains(got, "EnvironmentVariables") {
		t.Error("the job file holds an environment")
	}
	for _, bad := range []string{"\x1b[0m", "a\rb", "f\xff", "\uffff"} {
		if _, err := jobFile("label.1", []string{bad}, 0); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestOldJobs(t *testing.T) {
	now := time.Now()
	old, young := now.Add(-oldJobAge), now.Add(-oldJobAge/2)
	mine := jobLabel(12, old)
	listing := "services = {\n" +
		"\t       0      - \t" + mine + "\n" +
		"\t      42      - \t" + jobLabel(13, young) + "\n" +
		"\t       0      - \tcom.example." + mine + "\n" +
		"\t       0      - \t" + mine + ".more\n" +
		"\t       0      - \t" + jobPrefix + "x." + strings.TrimPrefix(mine, jobPrefix+"12.") + "\n" +
		"\t       0      - \t" + jobPrefix + "\n" +
		"}\n\t\"" + mine + "\" => enabled\n-\t0\t" + mine + "\n"
	if got := oldJobs(listing, now); !slices.Equal(got, []string{mine}) {
		t.Errorf("oldJobs = %q", got)
	}
}
