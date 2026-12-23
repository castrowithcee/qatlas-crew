package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func at(t *testing.T, st api.State, pane state.ID) {
	t.Helper()
	if st.View == nil || st.View.Pane != pane {
		t.Fatalf("the client is at %+v, want %s", st.View, pane)
	}
}

func TestNewClientIsWhereTheLastOneWas(t *testing.T) {
	dir := t.TempDir()
	s := startSaved(t, newFake(), dir, time.Hour)
	c, _ := s.attach(80, 24)
	first := c.space(api.Launch{})
	second := c.space(api.Launch{})
	other, _ := s.attach(80, 24)
	other.must(api.MethodPaneFocus, api.Target{ID: first.Pane}, nil)
	_, st := s.attach(80, 24)
	at(t, st, first.Pane)
	var own api.State
	c.must(api.MethodStateGet, nil, &own)
	at(t, own, second.Pane)

	c.must(api.MethodPaneFocus, api.Target{ID: second.Pane}, nil)
	c.conn.Close()
	_, st = s.attach(80, 24)
	at(t, st, second.Pane)
	s.stop()

	s = startSaved(t, newFake(), dir, time.Hour)
	_, st = s.attach(80, 24)
	at(t, st, second.Pane)
}

func TestMovingAboutKeepsNoOlderState(t *testing.T) {
	dir := t.TempDir()
	s := startSaved(t, newFake(), dir, 10*time.Millisecond)
	c, _ := s.attach(80, 24)
	first := c.space(api.Launch{})
	c.space(api.Launch{})
	testutil.WaitFor(t, deadline, "the save", func() bool { return strings.Count(savedState(dir), `"pane":{`) == 2 })
	history := filepath.Join(dir, "history")
	if err := os.RemoveAll(history); err != nil { // so that the next change would be kept
		t.Fatal(err)
	}
	before := savedState(dir)
	c.must(api.MethodPaneFocus, api.Target{ID: first.Pane}, nil)
	testutil.WaitFor(t, deadline, "the place to be saved", func() bool { return savedState(dir) != before })
	s.stop()
	if older, _ := os.ReadDir(history); len(older) != 0 {
		t.Errorf("%d older states after a change of place", len(older))
	}
}
