//go:build unix

package cli

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func TestSignals(t *testing.T) {
	l, tr := newHome(t), track(t)
	inherited, ours, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer inherited.Close()
	c := startClient(t, "signals", tr, func(cmd *exec.Cmd) { cmd.ExtraFiles = []*os.File{ours} })
	ours.Close()
	c.release()
	c.waitReady()
	pid := serverPID(t, l, "signals")
	for _, pid := range []int{pid, holderPID(t, l)} {
		if sid, err := unix.Getsid(pid); err != nil || sid != pid {
			t.Errorf("process %d is in session %d, %v", pid, sid, err)
		}
	}

	c.kill()
	// The client had this descriptor from its parent. The server and the
	// holder must not.
	if err := inherited.SetReadDeadline(time.Now().Add(deadline)); err != nil {
		t.Fatal(err)
	}
	if _, err := inherited.Read(make([]byte, 1)); err == nil || os.IsTimeout(err) {
		t.Errorf("the server holds a descriptor of the client: %v", err)
	}

	if err := syscall.Kill(pid, syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
	tr.waitBeats(t)
	connect(t, l, "signals")
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	waitGone(t, pid)
	tr.waitLive(t, 0)
	checkLog(t, l, "signals")
	if got := qcrew(t, 0, "list"); !strings.Contains(got, "stopped") {
		t.Error(got)
	}
}

func TestCrashIsLogged(t *testing.T) {
	l := newHome(t)
	startSession(t, l, "default")
	pid := serverPID(t, l, "default")
	if err := syscall.Kill(pid, syscall.SIGQUIT); err != nil {
		t.Fatal(err)
	}
	waitGone(t, pid)
	if log := readLog(t, l, "default"); !strings.Contains(log, "goroutine ") {
		t.Errorf("the log lacks the crash:\n%s", log)
	}
	qcrew(t, 0, "stop") // the holder waits for another server
}

// A shutdown of the system signals every process at about the same time. The
// panes stay saved, and their commands stand ready with the session.
func TestShutdownKeepsPanes(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	l := newHome(t)
	k := startTicker(t, l)
	server, holder, before := serverPID(t, l, session.Default), holderPID(t, l), k.pid
	for _, pid := range []int{holder, server} {
		if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
	}
	for _, pid := range []int{holder, server, before} {
		waitGone(t, pid)
	}
	k.pid = 0
	startSession(t, l, session.Default)
	testutil.WaitFor(t, deadline, "the command", func() bool { return strings.Contains(k.text(), "test-tick") })
	if len(k.ticks()) > 0 {
		t.Error("the program runs by itself")
	}
	if err := call(connect(t, l, session.Default), api.MethodPaneInput, api.PaneInput{Pane: k.pane, Data: []byte("\r")}, nil); err != nil {
		t.Fatal(err)
	}
	testutil.WaitFor(t, deadline, "the program", func() bool { return len(k.ticks()) > 0 })
	if k.pid == before {
		t.Error("the program is the old one")
	}
	k.stop()
}

// Without its holder the server goes on, and the next program gets a new one.
func TestServerStartsAnotherHolder(t *testing.T) {
	l := newHome(t)
	k := startTicker(t, l)
	kill(t, holderPID(t, l))
	waitGone(t, k.pid)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	k.pid = 0
	create := api.SpaceCreate{Launch: api.Launch{Command: []string{exe, "test-tick", k.path}}}
	var made api.Created
	if err := call(connect(t, l, session.Default), api.MethodSpaceCreate, create, &made); err != nil {
		t.Fatal(err)
	}
	lost := k.pane
	k.pane = made.Pane
	testutil.WaitFor(t, deadline, "the program", func() bool { return len(k.ticks()) > 0 })
	var st api.State
	if err := call(connect(t, l, session.Default), api.MethodStateGet, nil, &st); err != nil {
		t.Fatal(err)
	}
	if len(st.Panes) != 2 || st.Panes[0].ID != lost || st.Panes[0].Status != api.StatusFailed {
		t.Errorf("panes %+v", st.Panes)
	}
	k.stop()
}
