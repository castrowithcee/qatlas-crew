package server

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func TestPaneQueries(t *testing.T) {
	_, c, made, term := script(t)
	var right api.Created
	c.must(api.MethodPaneSplit, api.PaneSplit{Pane: made.Pane, Direction: api.Right}, &right)

	var next api.Neighbor
	c.must(api.MethodPaneNeighbor, api.PaneDirection{Pane: made.Pane, Direction: api.Right}, &next)
	if next.Pane != right.Pane {
		t.Errorf("neighbor = %q, want %q", next.Pane, right.Pane)
	}
	var edges api.Edges
	c.must(api.MethodPaneEdges, api.Target{ID: made.Pane}, &edges)
	if edges != (api.Edges{Left: true, Up: true, Down: true}) {
		t.Errorf("edges = %+v", edges)
	}
	err := c.call(api.MethodPaneZoom, api.PaneZoom{ID: made.Pane, Mode: "maybe"}, nil)
	if codeOf(err) != api.CodeInvalid {
		t.Errorf("zoom with an unknown mode: %v", err)
	}

	var got api.Processes
	c.must(api.MethodPaneProcesses, api.Target{ID: made.Pane}, &got)
	if len(got.Foreground) != 0 || len(got.Background) != 0 {
		t.Errorf("processes of a system that tells nothing: %+v", got)
	}
	vim := pty.Process{ID: pty.ProcessID{PID: 7}, Name: "vim", Args: []string{"vim", "a\x1b[2J"}}
	sleep := pty.Process{ID: pty.ProcessID{PID: 8}, Name: "sleep", Args: []string{"sleep", strings.Repeat("9", 2*maxArgs)}}
	term.mu.Lock()
	term.job, term.others = []pty.Process{vim}, []pty.Process{vim, sleep}
	term.mu.Unlock()
	c.must(api.MethodPaneProcesses, api.Target{ID: made.Pane}, &got)
	if len(got.Foreground) != 1 || got.Foreground[0].Args[1] != "a[2J" || len(got.Background) != 1 ||
		got.Background[0].PID != 8 || len(got.Background[0].Args[1]) > maxArgs {
		t.Errorf("processes: %+v", got)
	}
}

func TestPaneReadColors(t *testing.T) {
	_, c, made, term := script(t)
	term.say(t, "\x1b]8;;https://example.test\x1b\\\x1b[32mgreen\x1b[0m\x1b]8;;\x1b\\\r\nplain")
	var out api.PaneText
	c.must(api.MethodPaneRead, api.PaneRead{Pane: made.Pane, Colors: true}, &out)
	rest := api.StyleSequence.ReplaceAllString(out.Text, "")
	if rest != "green\nplain" || !strings.Contains(out.Text, "\x1b[") {
		t.Errorf("with colors: %q", out.Text)
	}
	c.must(api.MethodPaneRead, api.PaneRead{Pane: made.Pane}, &out)
	if out.Text != "green\nplain" {
		t.Errorf("without colors: %q", out.Text)
	}
}

func TestEventsWait(t *testing.T) {
	s, c, made, _ := script(t)
	wait := func(p api.EventsWait) <-chan error {
		ch := make(chan error, 1)
		var res api.EventMatch
		go func() {
			err := c.call(api.MethodEventsWait, p, &res)
			if err == nil && (res.Event != p.Event || res.Seq == 0) {
				t.Errorf("answer: %+v", res)
			}
			ch <- err
		}()
		testutil.WaitFor(t, deadline, "the wait", func() bool {
			s.mu.Lock()
			defer s.mu.Unlock()
			return len(s.eventWaits) > 0
		})
		return ch
	}
	other := s.connect()
	rename := func(pane state.ID) { other.must(api.MethodPaneRename, api.Rename{ID: pane, Name: "n"}, nil) }

	done := wait(api.EventsWait{Event: state.EvPaneRenamed, Pane: made.Pane})
	rename(made.Pane)
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	// An event from before the request counts with After.
	var st api.State
	c.must(api.MethodStateGet, nil, &st)
	rename(made.Pane)
	var res api.EventMatch
	c.must(api.MethodEventsWait, api.EventsWait{Event: state.EvPaneRenamed, After: &st.Seq}, &res)
	if res.Data.Pane != made.Pane || res.Seq <= st.Seq {
		t.Errorf("after: %+v", res)
	}

	done = wait(api.EventsWait{Event: state.EvPaneRenamed, Pane: made.Pane})
	other.must(api.MethodPaneClose, api.Target{ID: made.Pane}, nil)
	if err := <-done; codeOf(err) != api.CodePaneEnded {
		t.Errorf("pane closed: %v", err)
	}
}

func TestEventsWaitRefusals(t *testing.T) {
	_, c, made, _ := script(t)
	c.must(api.MethodPaneSplit, api.PaneSplit{Pane: made.Pane, Direction: api.Right}, nil)
	c.must(api.MethodPaneClose, api.Target{ID: made.Pane}, nil)
	for _, bad := range []api.EventsWait{
		{Event: "pane.clipboard"}, {Event: "layout.changed"}, {Event: state.EvPaneRenamed, AgentStatus: api.AgentIdle},
		{Event: state.EvPaneUpdated, AgentStatus: api.AgentIdle},
	} {
		if err := c.call(api.MethodEventsWait, bad, nil); codeOf(err) != api.CodeInvalid {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	err := c.call(api.MethodEventsWait, api.EventsWait{Event: state.EvPaneClosed, Pane: made.Pane}, nil)
	if codeOf(err) != api.CodeNotFound {
		t.Errorf("a pane that is gone: %v", err)
	}
	err = c.call(api.MethodEventsWait, api.EventsWait{Event: state.EvNotice, TimeoutMS: 1}, nil)
	if codeOf(err) != api.CodeTimeout {
		t.Errorf("timeout: %v", err)
	}
}
