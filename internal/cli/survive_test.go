package cli

import (
	"bufio"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// playTick prints numbered lines without end and repeats what it is told. The
// file at path always holds the number of the last line.
func playTick(path string) error {
	go func() {
		in := bufio.NewScanner(os.Stdin)
		for in.Scan() {
			fmt.Printf("got [%s]\n", strings.TrimSpace(in.Text()))
		}
	}()
	for i := 1; i < int(lifetime/(10*time.Millisecond)); i++ {
		fmt.Printf("tick %d of %d.\n", i, os.Getpid())
		if err := os.WriteFile(path, []byte(strconv.Itoa(i)), 0o600); err != nil {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
	return nil
}

// ticker is a running playTick in a pane.
type ticker struct {
	t    *testing.T
	l    store.Layout
	path string
	pane state.ID
	pid  int
}

func startTicker(t *testing.T, l store.Layout) *ticker {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	k := &ticker{t: t, l: l, path: filepath.Join(shortDir(t), "tick")}
	startSession(t, l, session.Default)
	create := api.SpaceCreate{Launch: api.Launch{Command: []string{exe, "test-tick", k.path}}}
	var made api.Created
	if err := call(connect(t, l, session.Default), api.MethodSpaceCreate, create, &made); err != nil {
		t.Fatal(err)
	}
	k.pane = made.Pane
	k.waitFor(5)
	testutil.WaitFor(t, deadline, "the first line", func() bool { return len(k.ticks()) > 0 })
	return k
}

func (k *ticker) count() int {
	b, _ := os.ReadFile(k.path) // empty while it is written
	n, _ := strconv.Atoi(string(b))
	return n
}

func (k *ticker) waitFor(n int) {
	k.t.Helper()
	testutil.WaitFor(k.t, deadline, "the program to go on", func() bool { return k.count() >= n })
}

func (k *ticker) text() string {
	k.t.Helper()
	conn := connect(k.t, k.l, session.Default)
	defer conn.Close()
	var out api.PaneText
	read := api.PaneRead{Pane: k.pane, Source: api.SourceHistory, Unwrap: true}
	if err := call(conn, api.MethodPaneRead, read, &out); err != nil {
		k.t.Fatal(err)
	}
	return out.Text
}

var tickLine = regexp.MustCompile(`tick (\d+) of (\d+)\.`)

// ticks returns the numbers of the lines in the pane, which all have to come
// from the same process.
func (k *ticker) ticks() (seen []int) {
	k.t.Helper()
	for _, m := range tickLine.FindAllStringSubmatch(k.text(), -1) {
		n, _ := strconv.Atoi(m[1])
		pid, _ := strconv.Atoi(m[2])
		if k.pid == 0 {
			k.pid = pid
		}
		if pid != k.pid {
			k.t.Fatalf("line %d is from process %d, not %d", n, pid, k.pid)
		}
		seen = append(seen, n)
	}
	return seen
}

// checkContinued checks that the program is the same, that the lines up to
// last are there and that input reaches it.
func (k *ticker) checkContinued(last int) {
	k.t.Helper()
	testutil.WaitFor(k.t, deadline, "the output so far", func() bool {
		seen := k.ticks()
		return len(seen) > 0 && seen[len(seen)-1] >= last
	})
	seen := k.ticks()
	if runtime.GOOS == "windows" { // the console may leave out lines that scroll by
		if len(seen) < last/2 {
			k.t.Errorf("only %d of %d lines are left", len(seen), last)
		}
	} else {
		for i, n := range seen {
			if n != i+1 {
				k.t.Fatalf("line %d is where %d should be", n, i+1)
			}
		}
	}
	word := fmt.Sprintf("word-%d", last)
	conn := connect(k.t, k.l, session.Default)
	defer conn.Close()
	if err := call(conn, api.MethodPaneInput, api.PaneInput{Pane: k.pane, Data: []byte(word + "\r")}, nil); err != nil {
		k.t.Fatal(err)
	}
	testutil.WaitFor(k.t, deadline, "the answer", func() bool { return strings.Contains(k.text(), "got ["+word+"]") })
}

// stop ends the session and checks that nothing is left of it.
func (k *ticker) stop(pids ...int) {
	k.t.Helper()
	pids = append(pids, k.pid, holderPID(k.t, k.l))
	qcrew(k.t, 0, "stop")
	for _, pid := range pids {
		waitGone(k.t, pid)
	}
	if got := qcrew(k.t, 0, "list"); !strings.Contains(got, "stopped") {
		k.t.Error(got)
	}
	if log := readLog(k.t, k.l, session.Default); strings.Contains(log, "tick") || strings.Contains(log, "word-") {
		k.t.Errorf("the log holds what the program printed or read:\n%s", log)
	}
}

func TestProgramSurvivesAKilledServer(t *testing.T) {
	l := newHome(t)
	k := startTicker(t, l)
	holder := holderPID(t, l)
	for range 2 {
		kill(t, serverPID(t, l, session.Default))
		if got := qcrew(t, 0, "list"); !strings.Contains(got, "interrupted") {
			t.Errorf("after the crash: %s", got)
		}
		last := k.count() + 30
		k.waitFor(last)
		startSession(t, l, session.Default)
		k.checkContinued(last)
	}
	if got := holderPID(t, l); got != holder {
		t.Errorf("the holder is process %d, not %d", got, holder)
	}
	k.stop(serverPID(t, l, session.Default))
}

func TestRestartKeepsPrograms(t *testing.T) {
	l := newHome(t)
	k := startTicker(t, l)
	old := serverPID(t, l, session.Default)
	if got := qcrew(t, 0, "restart"); !strings.Contains(got, "restarted") {
		t.Error(got)
	}
	waitGone(t, old)
	k.checkContinued(k.count())
	// The same for a session without a server.
	kill(t, serverPID(t, l, session.Default))
	qcrew(t, 0, "restart")
	k.checkContinued(k.count())
	k.stop(serverPID(t, l, session.Default))
	if got := qcrew(t, 1, "restart"); !strings.Contains(got, "not running") {
		t.Error(got)
	}
}

// After an update the new program replaces the servers. If its server does not
// start, the programs still go on, and a later restart brings them back.
func TestRestartRunning(t *testing.T) {
	l := newHome(t)
	if done, err := session.RestartRunning(l, "no such program"); err != nil || len(done) != 0 {
		t.Errorf("without a session: %v, %v", done, err)
	}
	k := startTicker(t, l)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	old := serverPID(t, l, session.Default)
	done, err := session.RestartRunning(l, exe)
	if err != nil || len(done) != 1 || done[0] != session.Default {
		t.Errorf("restarted %v, %v", done, err)
	}
	waitGone(t, old)
	k.checkContinued(k.count())

	t.Setenv(envBroken, "1")
	done, err = session.RestartRunning(l, exe)
	if err == nil || !strings.Contains(err.Error(), "'qcrew session restart default'") || len(done) != 0 {
		t.Errorf("a server that does not start: %v, %v", done, err)
	}
	if got := qcrew(t, 0, "list"); !strings.Contains(got, "interrupted") {
		t.Error(got)
	}
	k.waitFor(k.count() + 10)
	t.Setenv(envBroken, "")
	qcrew(t, 0, "restart")
	k.checkContinued(k.count())
	k.stop(serverPID(t, l, session.Default))
}

// Stop and delete also reach programs whose server has crashed.
func TestStopAfterACrash(t *testing.T) {
	l := newHome(t)
	k := startTicker(t, l)
	kill(t, serverPID(t, l, session.Default))
	k.stop()

	k = startTicker(t, l)
	kill(t, serverPID(t, l, session.Default))
	holder := holderPID(t, l)
	qcrew(t, 0, "delete", session.Default)
	waitGone(t, k.pid)
	waitGone(t, holder)
	if left, _ := filepath.Glob(filepath.Join(l.Run(), "*")); len(left) > 0 {
		t.Errorf("%v are left", left)
	}
}

// A second holder gives way to the one that runs.
func TestOnlyOneHolder(t *testing.T) {
	l := newHome(t)
	k := startTicker(t, l)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	first := holderPID(t, l)
	for range 2 {
		if out, err := exec.Command(exe, session.HolderCommand, session.Default).CombinedOutput(); err != nil {
			t.Errorf("a second holder: %v: %s", err, out)
		}
	}
	if got := holderPID(t, l); got != first {
		t.Errorf("the holder is process %d, not %d", got, first)
	}
	k.checkContinued(k.count())
	k.stop()
}

// playForeignServer is the server of the default session in another version. It
// speaks no common protocol, or lacks the method that lets a server go.
func playForeignServer(kind string) error {
	layout, err := store.Home()
	if err != nil {
		return err
	}
	s, err := session.Open(layout, session.Default)
	if err != nil {
		return err
	}
	hello := proto.Hello{Version: proto.Version, MinVersion: proto.MinVersion, Program: "v0.0.1"}
	if kind == "protocol" {
		hello.Version, hello.MinVersion = proto.Version+1, proto.Version+1
	}
	return s.Host(func(l proto.Listener, _ *slog.Logger) error {
		time.AfterFunc(lifetime, func() { os.Exit(1) })
		for {
			rw, err := l.Accept()
			if err != nil {
				return err
			}
			conn, err := proto.ServerHandshake(rw, hello)
			if err != nil {
				_, _ = rw.Read(make([]byte, 1)) // the client has the answer when it hangs up
				rw.Close()
				continue
			}
			if in, err := conn.Recv(); err == nil {
				_ = conn.Send(&proto.Message{Kind: proto.KindResponse, ID: in.Message.ID,
					Error: &proto.Error{Code: api.CodeUnknownMethod}})
			}
			_, _ = conn.Recv()
			conn.Close()
		}
	})
}

func TestRestartReplacesForeignServers(t *testing.T) {
	l := newHome(t)
	k := startTicker(t, l)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	foreign := func(kind string) *exec.Cmd {
		kill(t, serverPID(t, l, session.Default))
		cmd := exec.Command(exe, "test-foreign-server", kind)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		go func() { _ = cmd.Wait() }()
		t.Cleanup(func() { _ = cmd.Process.Kill() })
		s, err := session.Open(l, session.Default)
		if err != nil {
			t.Fatal(err)
		}
		testutil.WaitFor(t, deadline, "the other server", func() bool {
			conn, err := s.Connect()
			if err == nil {
				conn.Close()
			}
			return err == nil || strings.Contains(err.Error(), "another protocol")
		})
		return cmd
	}
	other := foreign("protocol")
	qcrew(t, 0, "restart")
	waitGone(t, other.Process.Pid)
	k.checkContinued(k.count())

	other = foreign("method")
	if got := qcrew(t, 1, "restart"); !strings.Contains(got, "cannot leave the programs") {
		t.Error(got)
	}
	if !testutil.Alive(other.Process.Pid) {
		t.Error("a server that may hold programs was ended")
	}
	kill(t, other.Process.Pid)
	k.stop()
}
