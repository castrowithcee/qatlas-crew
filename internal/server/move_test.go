package server

import (
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func TestMovePaneKeepsTheProgramRunning(t *testing.T) {
	dir := t.TempDir()
	fake := newFake()
	s := startSaved(t, fake, dir, time.Hour)
	c, _ := s.attach(100, 40)
	home := c.space(api.Launch{})
	fake.next(t)
	other, _ := s.attach(60, 20)
	other.must(api.MethodPaneFocus, api.Target{ID: home.Pane}, nil)
	var split api.Created
	c.must(api.MethodPaneSplit, api.PaneSplit{Pane: home.Pane, Direction: api.Right, Focus: true}, &split)
	term := fake.next(t)
	var tab api.Created
	c.must(api.MethodTabCreate, api.TabCreate{Space: home.Space}, &tab)
	fake.next(t)

	term.waitSize(t, 49, 40)
	sizes, moves := term.resizes(), 0
	check := func(made api.Created, cols, rows uint16, changes int) {
		t.Helper()
		if made.Pane != split.Pane {
			t.Fatalf("moved %+v", made)
		}
		term.waitSize(t, cols, rows)
		sizes += changes
		if got := term.resizes(); got != sizes {
			t.Errorf("%d changes of size, want %d", got, sizes)
		}
		if made.Tab != split.Tab {
			t.Errorf("the tab is %s now, was %s", made.Tab, split.Tab)
		}
		word := string(made.Space) + strings.Repeat("+", moves) + ";"
		moves++
		c.typeText(split.Pane, word)
		term.waitInput(t, word)
		var st api.State
		c.must(api.MethodStateGet, nil, &st)
		at(t, st, split.Pane)
		other.must(api.MethodStateGet, nil, &st)
		if st.View == nil || st.View.Pane == "" {
			t.Fatalf("the other client is nowhere: %+v", st.View)
		}
	}
	var made api.Created
	c.must(api.MethodPaneMove, api.PaneMove{Pane: split.Pane, Tab: tab.Tab, Focus: true}, &made)
	check(made, 49, 40, 0)
	c.must(api.MethodPaneMove, api.PaneMove{Pane: split.Pane, Space: home.Space, Focus: true}, &made)
	check(made, 49, 40, 0)
	c.must(api.MethodPaneMove, api.PaneMove{Pane: split.Pane, NewSpace: true, Focus: true}, &made)
	check(made, 99, 40, 1)
	select {
	case <-fake.started:
		t.Error("a program was started anew")
	default:
	}
	s.stop()
	if raw := savedState(dir); strings.Count(raw, `{"id":"sp_`) != 2 || !strings.Contains(raw, `{"id":"`+string(made.Space)+`"`) {
		t.Errorf("saved %s", raw)
	}
}

func TestPaneMoveRefusalsAndLastPane(t *testing.T) {
	s := startServer(t, newFake())
	c, _ := s.attach(80, 24)
	first := c.space(api.Launch{})
	second := c.space(api.Launch{})
	c.wantCode(api.CodeInvalid, api.MethodPaneMove, api.PaneMove{Pane: first.Pane})
	c.wantCode(api.CodeNotFound, api.MethodPaneMove, api.PaneMove{Pane: first.Pane, Tab: "missing"})
	c.must(api.MethodPaneFocusLast, nil, nil)
	var st api.State
	c.must(api.MethodStateGet, nil, &st)
	at(t, st, first.Pane)
	c.must(api.MethodPaneFocusLast, nil, nil)
	c.must(api.MethodStateGet, nil, &st)
	at(t, st, second.Pane)
}
