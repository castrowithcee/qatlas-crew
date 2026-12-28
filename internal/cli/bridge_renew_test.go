package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// reached is what connecting from another machine came to.
type reached struct {
	peer string // the version of the server
	told []session.Renewal
	err  error
}

// reachOnce connects from another machine, whose data directory is the same as that of the target.
func reachOnce(l store.Layout) *reached {
	r := &reached{}
	target := remote.SSH{Target: "example.com", Layout: l, Program: os.Args[0],
		Renewed: func(what session.Renewal) { r.told = append(r.told, what) }}
	conn, err := target.Connect(context.Background(), session.Default)
	if r.err = err; err == nil {
		r.peer = conn.Agreed().Peer
		_ = conn.Close()
	}
	return r
}

func TestBridgeReplacesAnOlderServer(t *testing.T) {
	l := newHome(t)
	t.Setenv(envBridge, "1")
	install(t, oldVersion)
	k := startTicker(t, l)
	old := serverPID(t, l, session.Default)
	install(t, newVersion)

	// Commands and further connections leave it.
	conn, err := remote.SSH{Target: "example.com", Layout: l, Program: os.Args[0]}.Join(context.Background(), session.Default)
	if err != nil {
		t.Fatal(err)
	}
	if got := conn.Agreed().Peer; got != oldVersion {
		t.Errorf("joined a server of %s", got)
	}
	_ = conn.Close()

	if r := reachOnce(l); r.err != nil || r.peer != newVersion || !slices.Equal(r.told, []session.Renewal{{Version: newVersion}}) {
		t.Errorf("%+v", r)
	}
	waitGone(t, old)
	k.checkContinued(k.count())

	server := serverPID(t, l, session.Default)
	for _, version := range []string{newVersion, oldVersion, "dev"} {
		install(t, version)
		if r := reachOnce(l); r.err != nil || r.peer != newVersion || len(r.told) != 0 {
			t.Errorf("reached by %s: %+v", version, r)
		}
	}
	if got := serverPID(t, l, session.Default); got != server {
		t.Error("a server that is not older was replaced")
	}
	k.stop(server)
}

func TestBridgeJoinsNoStoppedServer(t *testing.T) {
	l := newHome(t)
	t.Setenv(envBridge, "1")
	install(t, oldVersion)
	startSession(t, l, session.Default)
	qcrew(t, 0, "stop")
	install(t, newVersion)
	target := remote.SSH{Target: "example.com", Layout: l, Program: os.Args[0]}
	if _, err := target.Join(context.Background(), session.Default); !errors.Is(err, remote.ErrNotRunning) {
		t.Error(err)
	}
	if got := servers(t, l); !slices.Equal(got, []string{oldVersion}) {
		t.Errorf("servers %v", got)
	}
}

// startBackground runs a program that ends with the server, and returns the file it counts in.
func startBackground(t *testing.T, k *ticker) string {
	t.Helper()
	c, err := client.Attach(connect(t, k.l, session.Default), api.Size{Cols: 80, Rows: 24}, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	path, answered := filepath.Join(shortDir(t), "background"), false
	run := api.CommandRun{Pane: k.pane, Type: api.CommandBackground, Command: exe + " test-tick " + path}
	c.Call(api.MethodCommandRun, run, func(_ json.RawMessage, err error) {
		if answered = true; err != nil {
			t.Error(err)
		}
	})
	testutil.WaitFor(t, deadline, "the command in the background", func() bool {
		if err := c.Sync(); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(path)
		return answered && len(b) > 0
	})
	return path
}

func TestBridgeKeepsAServerWithACommand(t *testing.T) {
	l := newHome(t)
	t.Setenv(envBridge, "1")
	install(t, oldVersion)
	k := startTicker(t, l)
	path := startBackground(t, k)
	server := serverPID(t, l, session.Default)
	install(t, newVersion)
	r := reachOnce(l)
	if r.err != nil || r.peer != oldVersion || len(r.told) != 1 || r.told[0].Version != oldVersion ||
		!strings.Contains(r.told[0].Kept, "in the background is still running") {
		t.Errorf("%+v", r)
	}
	if got := serverPID(t, l, session.Default); got != server {
		t.Error("the server was replaced")
	}
	count := func() int {
		b, _ := os.ReadFile(path)
		n, _ := strconv.Atoi(string(b))
		return n
	}
	start := 0
	testutil.WaitFor(t, deadline, "a number of the command", func() bool { start = count(); return start > 0 })
	testutil.WaitFor(t, deadline, "the command to go on", func() bool { return count() > start+10 })
	k.checkContinued(k.count())
	k.stop(server)
}

// A server from before the question whether something would end with it is not asked to leave.
func TestBridgeKeepsAServerThatCannotTell(t *testing.T) {
	l := newHome(t)
	t.Setenv(envBridge, "1")
	k := startTicker(t, l)
	kill(t, serverPID(t, l, session.Default))
	foreign := startForeignServer(t, l)
	install(t, newVersion)
	if r := reachOnce(l); r.err != nil || r.peer != "v0.0.1" || len(r.told) != 1 || !strings.Contains(r.told[0].Kept, "cannot tell") {
		t.Errorf("%+v", r)
	}
	if !testutil.Alive(foreign) {
		t.Error("a server that may hold programs was ended")
	}
	kill(t, foreign)
	k.stop()
}

func TestBridgesAtOnceReplaceOnlyOnce(t *testing.T) {
	l := newHome(t)
	t.Setenv(envBridge, "1")
	install(t, oldVersion)
	k := startTicker(t, l)
	install(t, newVersion)
	done := make(chan *reached, 3)
	for range cap(done) {
		go func() { done <- reachOnce(l) }()
	}
	for range cap(done) {
		r := <-done
		if r.err != nil || r.peer != newVersion || slices.ContainsFunc(r.told, func(w session.Renewal) bool { return w.Kept != "" }) {
			t.Errorf("%+v", r)
		}
	}
	if got := servers(t, l); !slices.Equal(got, []string{oldVersion, newVersion}) {
		t.Errorf("servers %v", got)
	}
	k.checkContinued(k.count())
	k.stop(serverPID(t, l, session.Default))
}

func TestBridgeWithAServerThatDoesNotStart(t *testing.T) {
	l := newHome(t)
	t.Setenv(envBridge, "1")
	install(t, oldVersion)
	k := startTicker(t, l)
	install(t, newVersion)
	t.Setenv(envBroken, "1")
	if r := reachOnce(l); r.err == nil || !strings.Contains(r.err.Error(), "could not start") {
		t.Errorf("%+v", r)
	}
	k.waitFor(k.count() + 10)
	t.Setenv(envBroken, "")
	if r := reachOnce(l); r.err != nil || r.peer != newVersion {
		t.Errorf("%+v", r)
	}
	k.checkContinued(k.count())
	k.stop(serverPID(t, l, session.Default))
}

// Clients from before that line skip everything up to the marker, and talk to the server right after it.
func TestOlderClientsReachARenewedServer(t *testing.T) {
	l := newHome(t)
	install(t, oldVersion)
	k := startTicker(t, l)
	install(t, newVersion)
	in, toBridge := io.Pipe()
	fromBridge, out := io.Pipe()
	ended := make(chan error, 1)
	go func() { ended <- remote.Bridge(l, session.Default, true, in, out) }()
	r := bufio.NewReader(fromBridge)
	for line := ""; line != "qcrew-remote-ready:1\n"; {
		var err error
		if line, err = r.ReadString('\n'); err != nil {
			t.Fatal(err)
		}
	}
	conn, err := proto.ClientHandshake(struct {
		io.Reader
		io.WriteCloser
	}{r, toBridge}, proto.Hello{Version: proto.Version, MinVersion: proto.MinVersion, Program: oldVersion})
	if err != nil {
		t.Fatal(err)
	}
	if got := conn.Agreed().Peer; got != buildinfo.Version {
		t.Errorf("the server is %s", got)
	}
	_ = conn.Close()
	_ = fromBridge.Close()
	if err := <-ended; err != nil {
		t.Error(err)
	}
	k.checkContinued(k.count())
	k.stop(serverPID(t, l, session.Default))
}

// Whoever sits at the target keeps the window, as with a replacement from there.
func TestWindowComesBackAfterABridge(t *testing.T) {
	l := newHome(t)
	t.Setenv(envBridge, "1")
	install(t, oldVersion)
	k := startQuiet(t, l)
	w := openWindow(t)
	w.shows(k, "word-one")
	install(t, newVersion)
	if r := reachOnce(l); r.err != nil || r.peer != newVersion {
		t.Errorf("%+v", r)
	}
	if !testutil.Wait(deadline, func() bool { return len(w.versions()) > 1 }) || !slices.Equal(w.versions(), []string{oldVersion, newVersion}) {
		t.Fatalf("opened by %v\n%q", w.versions(), w.Output())
	}
	w.shows(k, "word-two")
	qcrew(t, 0, "stop")
	if _, err := w.Wait(deadline); err != nil {
		t.Error(err)
	}
}
