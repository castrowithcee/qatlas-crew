package server

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// seesDiffs attaches a client that knows tabs for diffs.
func (s *testServer) seesDiffs(cols, rows int) *testClient {
	s.t.Helper()
	c := s.connect(proto.CapScreenDelta, proto.CapTabKinds, proto.CapTabMirrors, proto.CapTabDiffs)
	if !c.conn.Agreed().Has(proto.CapTabDiffs) {
		s.t.Error("the server knows no tabs for diffs")
	}
	c.must(api.MethodClientAttach, api.Size{Cols: cols, Rows: rows}, nil)
	return c
}

func TestOneTabForDiffs(t *testing.T) {
	save, dir := t.TempDir(), t.TempDir()
	fake := newFake()
	s := startSaved(t, fake, save, time.Hour)
	c := s.seesDiffs(100, 30)
	home := c.space(api.Launch{Dir: dir})
	fake.next(t)
	open := api.TabOpen{Kind: state.KindDiff, Space: home.Space, Focus: true}
	first := c.open(open)
	if tab := tabIn(t, c.state(), first.Tab); tab.Kind != state.KindDiff || tab.Dir != dir || first.AlreadyOpen {
		t.Errorf("opened %+v: %+v", first, tab)
	}
	c.must(api.MethodStackSplitTab, api.StackSplitTab{Tab: first.Tab, Stack: first.Stack, Direction: api.Right}, nil)
	c.must(api.MethodTabSelect, api.Target{ID: home.Tab}, nil)
	open.Stack = c.stacks(home.Space)[0].ID
	if again := c.open(open); again.Tab != first.Tab || !again.AlreadyOpen || c.state().View.Tab != first.Tab {
		t.Errorf("opened again %+v, want %+v", again, first)
	}
	c.wantCode(api.CodeInvalid, api.MethodTabOpen, api.TabOpen{Kind: state.KindDiff, Space: home.Space, Path: "a.go"})

	// A layout has no choice to show, and is not refused for the tab.
	if got := c.exported(home.Space).Root; got.Direction != "" || len(got.Tabs) != 1 || got.Tabs[0].Kind != state.KindTerminal {
		t.Errorf("exported %+v", got)
	}
	c.wantCode(api.CodeInvalid, api.MethodLayoutExport, api.Target{ID: first.Tab})

	before := c.state()
	s.stop()
	fake = newFake()
	s = startSaved(t, fake, save, time.Hour)
	c = s.seesDiffs(100, 30)
	fake.next(t)
	if after := c.state(); string(encode(before.Spaces)) != string(encode(after.Spaces)) || after.Notice != "" {
		t.Errorf("restored %s, notice %q", encode(after.Spaces), after.Notice)
	}
}

// One that knows tabs without a terminal draws that it is too old, any other gets a pane that did not start.
func TestOlderClientsMeetATabForDiffs(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c := s.seesDiffs(100, 30)
	home := c.space(api.Launch{Dir: t.TempDir()})
	fake.next(t)
	diff := c.open(api.TabOpen{Kind: state.KindDiff, Space: home.Space})
	plain, _ := s.attach(100, 30)
	for what, old := range map[string]*testClient{"knows kinds": s.drawsTabs(100, 30), "knows panes": plain} {
		old.must(api.MethodTabSelect, api.Target{ID: diff.Tab}, nil)
		want := state.ID("")
		if old == plain {
			want = diff.Tab
		}
		if st := old.state(); st.View.Tab != diff.Tab || st.View.Pane != want {
			t.Errorf("%s: view %+v", what, st.View)
		}
	}
	st := plain.state()
	i := slices.IndexFunc(st.Panes, func(p api.Pane) bool { return p.ID == diff.Tab })
	if i < 0 || st.Panes[i].Status != api.StatusFailed || !strings.Contains(st.Panes[i].Error, "newer version") {
		t.Errorf("panes %+v", st.Panes)
	}
	plain.must(api.MethodTabClose, api.Target{ID: diff.Tab}, nil)
	if st := plain.state(); st.View.Pane != home.Pane || len(st.Panes) != 1 {
		t.Errorf("state %s", encode(st))
	}
}
