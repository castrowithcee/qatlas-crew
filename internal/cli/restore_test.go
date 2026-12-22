package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// A server that is killed comes back with the same spaces, tabs and panes. The
// programs have gone on without it.
func TestSessionSurvivesAKilledServer(t *testing.T) {
	l, tr := newHome(t), track(t)
	c := startClient(t, session.Default, tr)
	c.release()
	c.waitReady()
	tr.waitLive(t, 1)
	var made api.State
	if err := call(connect(t, l, session.Default), api.MethodStateGet, nil, &made); err != nil {
		t.Fatal(err)
	}
	space := made.Spaces[0]
	if err := call(connect(t, l, session.Default), api.MethodTabCreate,
		api.TabCreate{Space: space.ID, Name: "second-tab"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := call(connect(t, l, session.Default), api.MethodPaneSplit, api.PaneSplit{
		Pane: space.Tabs[0].PaneIDs()[0], Direction: api.Right, Ratio: 0.3,
	}, nil); err != nil {
		t.Fatal(err)
	}
	var before api.State
	if err := call(connect(t, l, session.Default), api.MethodStateGet, nil, &before); err != nil {
		t.Fatal(err)
	}
	s, err := session.Open(l, session.Default)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(before.Spaces)
	testutil.WaitFor(t, deadline, "the save", func() bool {
		b, _ := os.ReadFile(filepath.Join(s.StateDir(), "state.json"))
		return strings.Contains(string(b), "second-tab") && strings.Contains(string(b), `"axis"`)
	})

	kill(t, serverPID(t, l, session.Default))
	tr.waitBeats(t)
	startSession(t, l, session.Default)
	tr.waitBeats(t)
	var after api.State
	if err := call(connect(t, l, session.Default), api.MethodStateGet, nil, &after); err != nil {
		t.Fatal(err)
	}
	if got, _ := json.Marshal(after.Spaces); string(got) != string(want) {
		t.Errorf("restored %s, want %s", got, want)
	}
	if len(after.Panes) != 3 {
		t.Errorf("panes %+v", after.Panes)
	}
	tr.note(func() {
		if len(tr.reports) != 1 {
			t.Errorf("the program was started %d times", len(tr.reports))
		}
	})
	qcrew(t, 0, "stop")
	tr.waitLive(t, 0)
	qcrew(t, 0, "delete", session.Default)
	if _, err := os.Stat(s.StateDir()); !os.IsNotExist(err) {
		t.Errorf("the files of the session are left: %v", err)
	}
}
