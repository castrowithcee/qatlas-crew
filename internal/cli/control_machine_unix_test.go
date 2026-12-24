//go:build !windows

package cli

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func TestCommandsReachTheMachine(t *testing.T) {
	here, there := otherMachine(t)
	startSession(t, there, "work")
	if _, err := remote.Add(here, "build", "dev@example.com", "work"); err != nil {
		t.Fatal(err)
	}
	// The pane this runs in is one of this machine.
	t.Setenv(envSession, "work")
	t.Setenv(envPane, "pn_1")
	far := func(code int, args ...string) string {
		t.Helper()
		out, said := ctl(t, "", code, append([]string{"--machine", "build"}, args...)...)
		return out + said
	}

	dir := shortDir(t)
	far(0, "space", "create", "--name", "distant", "--dir", dir, "--", "/bin/sh")
	says(t, far(0, "space", "list"), "distant")
	says(t, far(0, "tab", "list"), "w1:t1")
	far(0, "pane", "send", "w1:p1", "echo far-$((6*7))", "--enter")
	says(t, far(0, "pane", "wait", "w1:p1", "--text", "far-42", "--timeout", deadline.String()), "far-42")
	far(0, "agent", "list")
	reachesTerminals(t, far)
	says(t, far(0, "integration", "list"), "codex")
	says(t, far(1, "worktree", "list", "--cwd", dir), "repository")

	reader, writer := io.Pipe()
	ended := make(chan int, 1)
	go func() {
		ended <- RunControl([]string{"events", "--after", "0", "--machine", "build"}, strings.NewReader(""), writer, io.Discard)
		_ = writer.Close()
	}()
	if line, err := bufio.NewReader(reader).ReadString('\n'); err != nil || !strings.Contains(line, `"event"`) {
		t.Errorf("events printed %q, %v", line, err)
	}
	_ = reader.Close()

	says(t, far(2, "pane", "read"), "does not run in a pane")
	says(t, far(2, "space", "create", "--dir", "src"), "is not absolute")
	says(t, far(2, "agent", "explain", "claude"), "--target")
	says(t, far(1, "agent", "explain", "--target", "w1:p1"), "agent")
	says(t, far(2, "worktree", "list", "--cwd", "~/src"), "is not absolute")
	says(t, far(1, "api"), "leave out --machine")
	says(t, far(0, "pane", "report-agent", "--hook", "codex"), "leave out --machine")
	says(t, far(1, "--session", "other", "space", "list"), `"other" does not run on machine "build"`)
	if runs(t, there, "other") {
		t.Error("a command started a session")
	}
	_, said := ctl(t, "", 2, "--machine", "", "space", "list")
	says(t, said, "empty")

	s, err := session.Open(there, "work")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Stop(); err != nil { // which also ends the events
		t.Fatal(err)
	}
	<-ended
}

func reachesTerminals(t *testing.T, far func(int, ...string) string) {
	t.Helper()
	if _, reason := frames(t, far(0, "terminal", "session", "control", "w1:p1")); reason != "detached" {
		t.Errorf("the terminal closed with %q", reason)
	}
	says(t, far(0, "layout", "export", "w1:t1"), `"tabs"`)
	far(3, "events", "wait", "--event", "pane.exited", "--timeout", "1ms")
}

func TestCommandsWhoseMachineCannotBeUsed(t *testing.T) {
	here, _ := otherMachine(t)
	for name, target := range map[string]string{"off": "example.com", "locked": "locked.example.com", "bare": "missing.example.com"} {
		if _, err := remote.Add(here, name, target, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := remote.SetEnabled(here, "off", false); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		code int
		says string
	}{
		{"nope", 1, `no saved machine "nope"`},
		{"off", 1, "qcrew machine enable off"},
		{"locked", ExitMachine, "qcrew machine reconnect locked"},
		{"bare", ExitMachine, "not installed"},
	} {
		_, said := ctl(t, "", tt.code, "space", "list", "--machine", tt.name)
		says(t, said, tt.says)
		if strings.Contains(said, "may have taken effect") {
			t.Errorf("%s: nothing was sent, but %q", tt.name, said)
		}
	}
}

// brokenServer answers the state and then ends at the first other request.
func brokenServer(t *testing.T) (l *link, got func() []string) {
	t.Helper()
	near, far := net.Pipe()
	done := make(chan []string, 1)
	go func() {
		var methods []string
		defer func() { _ = far.Close(); done <- methods }()
		conn, err := proto.ServerHandshake(far, proto.Hello{Version: proto.Version, MinVersion: proto.MinVersion})
		if err != nil {
			return
		}
		for {
			in, err := conn.Recv()
			if err != nil {
				return
			}
			methods = append(methods, in.Message.Method)
			if in.Message.Method != api.MethodStateGet {
				return
			}
			_ = conn.Send(&proto.Message{Kind: proto.KindResponse, ID: in.Message.ID, Result: json.RawMessage(`{}`)})
		}
	}()
	conn, err := proto.ClientHandshake(near, proto.Hello{Version: proto.Version, MinVersion: proto.MinVersion})
	if err != nil {
		t.Fatal(err)
	}
	return &link{conn: conn, session: "work", machine: "build"}, func() []string { return <-done }
}

func TestBrokenCommandIsNotRepeated(t *testing.T) {
	l, got := brokenServer(t)
	if _, err := l.state(); err != nil {
		t.Fatal(err)
	}
	err := l.call(api.MethodSpaceCreate, api.SpaceCreate{}, nil)
	if err == nil {
		t.Fatal("no error")
	}
	says(t, err.Error(), "may have taken effect", "not repeated", "build")
	if methods := got(); len(methods) != 2 || methods[1] != api.MethodSpaceCreate {
		t.Errorf("the server got %q", methods)
	}
}

func TestConnectionBreaksWhileWaiting(t *testing.T) {
	here, there := otherMachine(t)
	startSession(t, there, "work")
	if _, err := remote.Add(here, "build", "dev@example.com", "work"); err != nil {
		t.Fatal(err)
	}
	ctl(t, "", 0, "--machine", "build", "space", "create", "--", "/bin/sh")
	pidFile := filepath.Join(os.Getenv("FAR"), "ssh.pid")
	before, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	killed := make(chan error, 1)
	go func() {
		var pid int
		testutil.Wait(deadline, func() bool {
			b, _ := os.ReadFile(pidFile)
			pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
			return pid != 0 && string(b) != string(before)
		})
		killed <- syscall.Kill(pid, syscall.SIGKILL)
	}()
	code := RunControl([]string{"--machine", "build", "pane", "wait", "w1:p1", "--text", "never", "--timeout", deadline.String()},
		strings.NewReader(""), io.Discard, io.Discard)
	if err := <-killed; err != nil {
		t.Fatal(err)
	}
	if code != ExitMachine {
		t.Errorf("exit code %d, want %d", code, ExitMachine)
	}
}
