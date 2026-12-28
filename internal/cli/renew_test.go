package cli

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/ptytest"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// They have no news, which would cover the session.
const oldVersion, newVersion = "v9.0.0", "v9.0.1-rc.1"

// takeVersion makes this process the version that is installed.
func takeVersion() {
	if b, err := os.ReadFile(os.Getenv(envInstalled)); err == nil {
		buildinfo.Version = string(b)
	}
}

// noteOpened adds the version of this process to the file for it.
func noteOpened() {
	f, err := os.OpenFile(os.Getenv(envOpened), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintln(f, buildinfo.Version)
}

// install puts a version in place, for this process and all that start from now on.
func install(t *testing.T, version string) {
	t.Helper()
	path := os.Getenv(envInstalled)
	if path == "" {
		path = filepath.Join(shortDir(t), "version")
		t.Setenv(envInstalled, path)
		before := buildinfo.Version
		t.Cleanup(func() { buildinfo.Version = before })
	}
	if err := os.WriteFile(path, []byte(version), 0o600); err != nil {
		t.Fatal(err)
	}
	buildinfo.Version = version
}

var serving = regexp.MustCompile(`msg=serving pid=\d+ version=(\S+)`)

// servers returns the versions of all servers the session has had.
func servers(t *testing.T, l store.Layout) (versions []string) {
	t.Helper()
	for _, m := range serving.FindAllStringSubmatch(readLog(t, l, session.Default), -1) {
		versions = append(versions, m[1])
	}
	return versions
}

// opened is what opening the session came to.
type opened struct {
	side ui.Sidebar
	said bytes.Buffer
	peer string // the version of the server
	err  error
}

func openOnce(l store.Layout) *opened {
	o := &opened{}
	s, err := session.Open(l, session.Default)
	if err != nil {
		o.err = err
		return o
	}
	conn, err := openHere(s, &o.side, &o.said)
	if o.err = err; err == nil {
		o.peer = conn.Agreed().Peer
		conn.Close()
	}
	return o
}

func TestOpenReplacesAnOlderServer(t *testing.T) {
	l := newHome(t)
	install(t, oldVersion)
	k := startTicker(t, l)
	old := serverPID(t, l, session.Default)
	install(t, newVersion)
	o := openOnce(l)
	if o.err != nil || o.peer != newVersion || !strings.Contains(o.side.Renewed, newVersion) || o.side.NotRenewed != "" {
		t.Errorf("%+v", o)
	}
	waitGone(t, old)
	k.checkContinued(k.count())

	server := serverPID(t, l, session.Default)
	for _, version := range []string{newVersion, oldVersion, "dev", "v0.0.0-pr.1", "v0.3.0-4-gabcdef0"} {
		install(t, version)
		if o := openOnce(l); o.err != nil || o.peer != newVersion || o.side.Renewed+o.side.NotRenewed+o.said.String() != "" {
			t.Errorf("opened by %s: %+v", version, o)
		}
	}
	if got := serverPID(t, l, session.Default); got != server {
		t.Error("a server that is not older was replaced")
	}
	k.stop(server)
}

// The holder has crashed and its programs with it, so there is nothing to lose.
func TestOpenReplacesAServerWithoutItsHolder(t *testing.T) {
	l := newHome(t)
	install(t, oldVersion)
	k := startTicker(t, l)
	kill(t, holderPID(t, l))
	waitGone(t, k.pid)
	install(t, newVersion)
	if o := openOnce(l); o.err != nil || o.peer != newVersion {
		t.Errorf("%+v", o)
	}
	qcrew(t, 0, "stop")
}

// startForeignServer starts a server without the method that lets it go, and returns its process.
func startForeignServer(t *testing.T, l store.Layout) int {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	foreign := exec.Command(exe, "test-foreign-server", "method")
	if err := foreign.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = foreign.Wait() }()
	t.Cleanup(func() { _ = foreign.Process.Kill() })
	testutil.WaitFor(t, deadline, "the other server", func() bool {
		b, _ := os.ReadFile(filepath.Join(l.Run(), session.Default+".lock"))
		return strings.TrimSpace(string(b)) == fmt.Sprint(foreign.Process.Pid)
	})
	return foreign.Process.Pid
}

func TestOpenKeepsAServerThatCannotTellWhatEnds(t *testing.T) {
	l := newHome(t)
	k := startTicker(t, l)
	kill(t, serverPID(t, l, session.Default))
	foreign := startForeignServer(t, l)
	install(t, newVersion)
	o := openOnce(l)
	if o.err != nil || o.peer != "v0.0.1" || o.side.Renewed+o.said.String() != "" ||
		!strings.Contains(o.side.NotRenewed, "cannot tell whether something would end with it. Replace it with 'qcrew session restart "+session.Default+"'") {
		t.Errorf("%+v", o)
	}
	if !testutil.Alive(foreign) {
		t.Error("a server that may hold programs was ended")
	}
	kill(t, foreign)
	k.stop()
}

func TestOpenWithAServerThatDoesNotStart(t *testing.T) {
	l := newHome(t)
	install(t, oldVersion)
	k := startTicker(t, l)
	install(t, newVersion)
	t.Setenv(envBroken, "1")
	if o := openOnce(l); o.err == nil || !strings.Contains(o.err.Error(), "could not start") || !strings.Contains(o.err.Error(), "programs of the session go on") {
		t.Errorf("%+v", o)
	}
	k.waitFor(k.count() + 10)
	t.Setenv(envBroken, "")
	if o := openOnce(l); o.err != nil || o.peer != newVersion {
		t.Errorf("%+v", o)
	}
	k.checkContinued(k.count())
	k.stop(serverPID(t, l, session.Default))
}

func TestOpenedAtOnceReplaceOnlyOnce(t *testing.T) {
	l := newHome(t)
	install(t, oldVersion)
	k := startTicker(t, l)
	install(t, newVersion)
	done := make(chan *opened, 3)
	for range cap(done) {
		go func() { done <- openOnce(l) }()
	}
	for range cap(done) {
		if o := <-done; o.err != nil || o.peer != newVersion || o.side.NotRenewed != "" {
			t.Errorf("%+v", o)
		}
	}
	if got := servers(t, l); !slices.Equal(got, []string{oldVersion, newVersion}) {
		t.Errorf("servers %v", got)
	}
	k.checkContinued(k.count())
	k.stop(serverPID(t, l, session.Default))
}

// window is qcrew in a terminal of its own.
type window struct {
	*ptytest.Terminal
	t      *testing.T
	opened string // the file with the versions that have opened the session in it
}

func openWindow(t *testing.T, env ...string) *window {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	w := &window{t: t, opened: filepath.Join(shortDir(t), "opened")}
	env = append(env, "TERM=xterm-256color", envOpened+"="+w.opened)
	// Which of two values for one name counts differs between systems.
	inherited := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.ContainsFunc(env, func(own string) bool { return strings.HasPrefix(own, name+"=") })
	})
	w.Terminal, err = ptytest.Start(ptytest.Command{Path: exe, Args: []string{"session", "attach"}, Dir: shortDir(t),
		Env: append(inherited, env...)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	return w
}

// versions are those that have opened the session in the window.
func (w *window) versions() []string {
	b, _ := os.ReadFile(w.opened)
	return strings.Fields(string(b))
}

// shows waits until the window shows a new word that is typed into the pane from elsewhere.
func (w *window) shows(k *ticker, word string) {
	w.t.Helper()
	conn := connect(w.t, k.l, session.Default)
	defer conn.Close()
	if err := call(conn, api.MethodPaneInput, api.PaneInput{Pane: k.pane, Data: []byte(word + "\r")}, nil); err != nil {
		w.t.Fatal(err)
	}
	if err := w.WaitForText(deadline, word); err != nil {
		w.t.Fatalf("%q does not show: %v\n%q", word, err, w.Output())
	}
}

// playWords repeats what it is told, and prints nothing else.
func playWords() error {
	time.AfterFunc(lifetime, func() { os.Exit(1) })
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		fmt.Printf("got [%s]\n", strings.TrimSpace(in.Text()))
	}
	return in.Err()
}

// startQuiet starts the session with a program that prints only what it is told.
func startQuiet(t *testing.T, l store.Layout) *ticker {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	startSession(t, l, session.Default)
	var made api.Created
	create := api.SpaceCreate{Launch: api.Launch{Command: []string{exe, "test-words"}}}
	if err := call(connect(t, l, session.Default), api.MethodSpaceCreate, create, &made); err != nil {
		t.Fatal(err)
	}
	return &ticker{t: t, l: l, pane: made.Pane}
}

// Open windows come back by themselves, each with the program that is installed for it, and never replace the newer server.
func TestWindowsComeBack(t *testing.T) {
	l := newHome(t)
	install(t, oldVersion)
	k := startQuiet(t, l)
	updated := openWindow(t)
	stays := filepath.Join(shortDir(t), "version") // of another installation
	if err := os.WriteFile(stays, []byte(oldVersion), 0o600); err != nil {
		t.Fatal(err)
	}
	other := openWindow(t, envInstalled+"="+stays)
	updated.shows(k, "word-one")
	other.shows(k, "word-two")

	install(t, newVersion)
	third := openWindow(t)
	back := func(w *window, want ...string) {
		t.Helper()
		if !testutil.Wait(deadline, func() bool { return len(w.versions()) >= len(want) }) || !slices.Equal(w.versions(), want) {
			t.Fatalf("opened by %v, want %v\n%q", w.versions(), want, w.Output())
		}
	}
	back(updated, oldVersion, newVersion)
	back(other, oldVersion, oldVersion)
	updated.shows(k, "word-three")
	other.shows(k, "word-four")
	third.shows(k, "word-five")

	// The same after a restart by hand.
	qcrew(t, 0, "restart")
	back(updated, oldVersion, newVersion, newVersion)
	back(other, oldVersion, oldVersion, oldVersion)
	back(third, newVersion, newVersion)
	updated.shows(k, "word-six")
	other.shows(k, "word-seven")
	third.shows(k, "word-eight")
	if got := servers(t, l); !slices.Equal(got, []string{oldVersion, newVersion, newVersion}) {
		t.Errorf("servers %v", got)
	}

	// A session that is stopped stays so.
	qcrew(t, 0, "stop")
	for _, w := range []*window{updated, other, third} {
		if _, err := w.Wait(deadline); err != nil {
			t.Error(err)
		}
	}
	back(third, newVersion, newVersion)
}

func TestOpenAgainAfterAStop(t *testing.T) {
	l := newHome(t)
	startSession(t, l, session.Default)
	qcrew(t, 0, "stop")
	qcrew(t, 0, "delete", session.Default)
	s, err := session.Open(l, session.Default)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := openAgain(s, nil, []string{"session", "attach", s.Name()}, &out); err != nil || !strings.Contains(out.String(), "has stopped") {
		t.Errorf("%v: %s", err, out.String())
	}
	var status exitStatus
	if errors.As(err, &status) {
		t.Error("a program was started")
	}
}

// Where texts were kept, the paths stay on the screen until the user opens the session again.
func TestKeptTextsHoldBackTheNextServer(t *testing.T) {
	var out strings.Builder
	if err := heldBack(ui.ErrHandover, &far{}, &ui.Prompts{}, &out); !errors.Is(err, ui.ErrHandover) || out.Len() != 0 {
		t.Errorf("%v, %q", err, out.String())
	}
	if err := heldBack(ui.ErrHandover, &far{}, &ui.Prompts{Kept: []string{"draft.md"}}, &out); err != nil ||
		!strings.Contains(out.String(), "Run qcrew again") {
		t.Errorf("%v, %q", err, out.String())
	}
}
