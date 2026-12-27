package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func (c *testClient) stacks(space state.ID) []api.StackInfo {
	c.t.Helper()
	var out api.Stacks
	c.must(api.MethodStackList, api.StackList{Space: space}, &out)
	return out.Stacks
}

func TestStacksShowSeveralTabs(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c, _ := s.attach(100, 40)
	home := c.space(api.Launch{})
	first := fake.next(t)
	left := c.stacks(home.Space)[0].ID

	var hidden api.Created
	c.must(api.MethodTabCreate, api.TabCreate{Stack: left}, &hidden)
	covered := fake.next(t)
	var right api.StackCreated
	c.must(api.MethodStackSplit, api.StackSplit{Stack: left, Direction: api.Right}, &right)
	second := fake.next(t)

	first.print(t, "left side")
	covered.print(t, "in the covered tab")
	second.print(t, "right side")
	c.waitScreen(home.Pane, "left side")
	c.waitScreen(right.Pane, "right side")
	if got := c.screen(hidden.Pane); got != "" {
		t.Errorf("a covered tab was sent: %q", got)
	}
	// Half of the space, less the columns of the scrollbar and of the line between them.
	first.waitSize(t, 48, 40)
	covered.waitSize(t, 48, 40)
	second.waitSize(t, 49, 40)
	st := c.state()
	if st.View == nil || st.View.Stack != left || !slices.Equal(st.View.Shown, []state.ID{home.Tab, right.Tab}) {
		t.Errorf("view %+v", st.View)
	}

	other := s.connect(proto.CapScreenDelta, proto.CapBackground)
	other.must(api.MethodClientAttach, api.ClientAttach{Size: api.Size{Cols: 60, Rows: 20}, Background: true}, nil)
	second.print(t, " more")
	c.waitScreen(right.Pane, "right side more")
	if other.screen(right.Pane) != "" || other.screen(home.Pane) != "" {
		t.Error("a client in the background got screens")
	}
	other.must(api.MethodClientBackground, api.ClientBackground{}, nil)
	other.waitScreen(right.Pane, "right side")
	other.waitScreen(home.Pane, "left side")
	other.typeText(right.Pane, "x")
	first.waitSize(t, 28, 20)
	covered.waitSize(t, 28, 20)
	second.waitSize(t, 29, 20)
	// The covered tab comes into sight in place of the other one.
	other.must(api.MethodTabSelect, api.Target{ID: hidden.Tab}, nil)
	other.waitScreen(hidden.Pane, "in the covered tab")
}

func TestStackMethodsAndRefusals(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c, _ := s.attach(100, 40)
	home := c.space(api.Launch{})
	fake.next(t)
	away := c.space(api.Launch{})
	fake.next(t)
	left, far := c.stacks(home.Space)[0].ID, c.stacks(away.Space)[0].ID

	seq := c.state().Seq
	c.wantCode(api.CodeInvalid, api.MethodTabCreate, api.TabCreate{Space: home.Space, Stack: far})
	c.wantCode(api.CodeNotFound, api.MethodTabCreate, api.TabCreate{Stack: home.Tab})
	c.wantCode(api.CodeNotFound, api.MethodStackSplit, api.StackSplit{Stack: home.Pane, Direction: api.Right})
	c.wantCode(api.CodeInvalid, api.MethodStackSplit, api.StackSplit{Stack: left, Direction: "sideways"})
	c.wantCode(api.CodeInvalid, api.MethodStackSplit, api.StackSplit{Stack: left, Direction: api.Up, Ratio: 2})
	c.wantCode(api.CodeInvalid, api.MethodStackSplitTab, api.StackSplitTab{Tab: home.Tab, Stack: left, Direction: api.Up})
	c.wantCode(api.CodeInvalid, api.MethodStackSplitTab, api.StackSplitTab{Tab: home.Tab, Stack: far, Direction: api.Up})
	c.wantCode(api.CodeInvalid, api.MethodStackMoveTab, api.StackMoveTab{Tab: home.Tab, Stack: left, Index: -1})
	c.wantCode(api.CodeInvalid, api.MethodStackResize, api.StackRatio{Stack: left, Side: api.Right, Ratio: 0.5})
	c.wantCode(api.CodeNotFound, api.MethodStackFocus, api.Target{ID: home.Tab})
	if got := c.state().Seq; got != seq {
		t.Errorf("a refusal changed the session: %d events", got-seq)
	}

	var added api.Created
	c.must(api.MethodTabCreate, api.TabCreate{Stack: left}, &added)
	fake.next(t)
	var right api.StackCreated
	c.must(api.MethodStackSplitTab, api.StackSplitTab{Tab: added.Tab, Stack: left, Direction: api.Right}, &right)
	c.waitEvent(state.EvStackCreated, func(e api.Event) bool { return e.Stack == right.Stack })
	c.must(api.MethodStackResize, api.StackRatio{Stack: left, Side: api.Right, Ratio: 0.7}, nil)
	c.must(api.MethodStackFocus, api.Target{ID: right.Stack}, nil)
	got := c.stacks(home.Space)
	if len(got) != 2 || got[0].Cols != 70 || got[1].X != 70 || !got[1].Active || got[1].Tab != added.Tab {
		t.Errorf("stacks %+v", got)
	}
	c.must(api.MethodStackEven, api.StackEven{Stack: left}, nil)
	if got := c.stacks(home.Space); got[0].Cols != 50 {
		t.Errorf("stacks %+v", got)
	}

	var made api.LayoutApplied
	c.must(api.MethodLayoutApply, api.LayoutApply{Tab: added.Tab, Layout: api.Layout{Format: api.LayoutFormatPanes,
		Tabs: []api.LayoutTab{{}}}}, &made)
	fake.next(t)
	if got := c.stacks(home.Space); len(got) != 2 || !slices.Equal(got[1].Tabs, made.Tabs) {
		t.Errorf("after the layout %+v", got)
	}

	c.must(api.MethodStackMoveTab, api.StackMoveTab{Tab: made.Tabs[0], Stack: left}, nil)
	if got := c.stacks(home.Space); len(got) != 1 || !slices.Equal(got[0].Tabs, []state.ID{made.Tabs[0], home.Tab}) {
		t.Errorf("after the move %+v", got)
	}
}

// twoStacks makes a space with a second stack and returns both programs.
func twoStacks(t *testing.T, c *testClient, fake *fakeStarter) (home api.Created, right api.StackCreated) {
	t.Helper()
	home = c.space(api.Launch{})
	fake.next(t)
	left := c.stacks(home.Space)[0].ID
	c.must(api.MethodStackSplit, api.StackSplit{Stack: left, Direction: api.Right}, &right)
	fake.next(t)
	return home, right
}

func TestStacksSurviveRestart(t *testing.T) {
	dir := t.TempDir()
	fake := newFake()
	s := startSaved(t, fake, dir, time.Hour)
	c, _ := s.attach(100, 40)
	twoStacks(t, c, fake)
	before := c.state()
	s.stop()

	fake = newFake()
	s = startSaved(t, fake, dir, time.Hour)
	c, after := s.attach(100, 40)
	if a, b := encode(before.Spaces), encode(after.Spaces); string(a) != string(b) || after.Notice != "" {
		t.Errorf("restored %s, want %s, notice %q", b, a, after.Notice)
	}
	s.stop()

	saveWithoutStacks(t, dir)
	fake = newFake()
	s = startSaved(t, fake, dir, time.Hour)
	c, after = s.attach(100, 40)
	got := c.stacks(after.Spaces[0].ID)
	if after.Notice != "" || len(got) != 1 || len(got[0].Tabs) != 2 || len(after.Panes) != 2 {
		t.Errorf("loaded %+v with %d panes, notice %q", got, len(after.Panes), after.Notice)
	}
}

// saveWithoutStacks rewrites the saved session as a server without stacks did.
func saveWithoutStacks(t *testing.T, dir string) {
	t.Helper()
	var saved map[string]any
	if err := json.Unmarshal([]byte(savedState(dir)), &saved); err != nil {
		t.Fatal(err)
	}
	dropStacks(t, saved)
	raw, _ := json.Marshal(saved)
	if err := os.WriteFile(filepath.Join(dir, "state.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func dropStacks(t *testing.T, v map[string]any) {
	t.Helper()
	for _, x := range v {
		if inner, ok := x.(map[string]any); ok {
			dropStacks(t, inner)
		}
	}
	spaces, _ := v["spaces"].([]any)
	for _, sp := range spaces {
		space := sp.(map[string]any)
		delete(space, "root")
		for _, tab := range space["tabs"].([]any) {
			delete(tab.(map[string]any), "stack")
		}
	}
}

func TestStacksSurviveHandover(t *testing.T) {
	for name, old := range map[string]bool{"with stacks": false, "saved without stacks": true} {
		t.Run(name, func(t *testing.T) { handOverStacks(t, old) })
	}
}

func handOverStacks(t *testing.T, old bool) {
	t.Helper()
	fake := newFake()
	h := startHolder(t, fake, 0)
	s := h.server()
	c, _ := s.attach(100, 40)
	home, right := twoStacks(t, c, fake)
	before := c.stacks(home.Space)
	s.leave()
	if old {
		saveWithoutStacks(t, h.dir)
	}

	s = h.server()
	c, _ = s.attach(100, 40)
	got := c.stacks(home.Space)
	switch {
	case old && (len(got) != 1 || len(got[0].Tabs) != 2):
		t.Errorf("stacks %+v", got)
	case !old && (len(got) != 2 || got[0].ID != before[0].ID || got[1].ID != before[1].ID):
		t.Errorf("stacks %+v, want %+v", got, before)
	}
	testutil.WaitFor(t, deadline, "both programs", func() bool {
		return !slices.ContainsFunc(c.state().Panes, func(p api.Pane) bool { return p.Status != api.StatusRunning })
	})
	c.typeText(right.Pane, "hello")
	select {
	case <-fake.started:
		t.Error("a program was started anew")
	default:
	}
}

func TestStackBelowTheTopLeavesARowForItsTabs(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c, _ := s.attach(100, 40)
	home := c.space(api.Launch{})
	top := fake.next(t)
	c.must(api.MethodStackSplit, api.StackSplit{Stack: c.stacks(home.Space)[0].ID, Direction: api.Down}, nil)
	below := fake.next(t)
	top.waitSize(t, 99, 20)
	below.waitSize(t, 99, 19)
}

func TestStackZoomSwapAndFocusLast(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c, _ := s.attach(100, 40)
	home := c.space(api.Launch{})
	first := fake.next(t)
	left := c.stacks(home.Space)[0].ID
	var right api.StackCreated
	c.must(api.MethodStackSplit, api.StackSplit{Stack: left, Direction: api.Right, Focus: true}, &right)
	second := fake.next(t)

	c.must(api.MethodStackZoom, api.StackZoom{Space: home.Space}, nil)
	first.waitSize(t, 99, 40)
	second.waitSize(t, 99, 40)
	if v := c.state().View; !slices.Equal(v.Shown, []state.ID{right.Tab}) || !slices.Equal(v.Active, []state.ID{home.Tab, right.Tab}) {
		t.Errorf("zoomed view %+v", v)
	}
	first.print(t, "out of sight")
	c.must(api.MethodStackFocusLast, nil, nil)
	c.waitScreen(home.Pane, "out of sight")
	e := c.waitEvent(state.EvClientView, func(e api.Event) bool { return e.Stack == left && e.View != nil })
	if !slices.Equal(e.View.Shown, []state.ID{home.Tab}) || e.View.Stack != left {
		t.Errorf("view in the event %+v", e.View)
	}
	c.must(api.MethodStackZoom, api.StackZoom{Space: home.Space, Mode: api.ZoomOff}, nil)
	first.waitSize(t, 48, 40)
	c.must(api.MethodStackSwap, api.StackSwap{Stack: left, With: right.Stack}, nil)
	if got := c.stacks(home.Space); got[0].ID != right.Stack || got[1].ID != left || !got[1].Active {
		t.Errorf("after the swap %+v", got)
	}

	c.wantCode(api.CodeInvalid, api.MethodStackZoom, api.StackZoom{Space: home.Space, Mode: "half"})
	c.wantCode(api.CodeNotFound, api.MethodStackZoom, api.StackZoom{Space: left})
	c.wantCode(api.CodeNotFound, api.MethodStackSwap, api.StackSwap{Stack: home.Tab, With: left})
	c.wantCode(api.CodeInvalid, api.MethodStackSwap, api.StackSwap{Stack: left, With: home.Tab})
}

// A phone and a wide terminal at the same space: the programs have the size of
// the one that acts, and each gets the screens it shows.
func TestNarrowClientShowsOneTab(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	wide, _ := s.attach(100, 40)
	home := wide.space(api.Launch{})
	first := fake.next(t)
	var right api.StackCreated
	wide.must(api.MethodStackSplit, api.StackSplit{Stack: wide.stacks(home.Space)[0].ID, Direction: api.Right}, &right)
	second := fake.next(t)
	second.waitSize(t, 49, 40)

	phone := s.connect(proto.CapScreenDelta, proto.CapBackground)
	var st api.State
	phone.must(api.MethodClientAttach, api.ClientAttach{Size: api.Size{Cols: 40, Rows: 50, OneTab: true}}, &st)
	first.waitSize(t, 39, 50)
	second.waitSize(t, 39, 50)
	if !st.Spaces[0].OneTab || !slices.Equal(st.View.Shown, []state.ID{home.Tab}) || len(st.View.Active) != 2 {
		t.Errorf("the phone looks at %+v", st.View)
	}
	wide.waitEvent(state.EvStacksChanged, func(e api.Event) bool { return e.Client == phone.state().View.Client })

	wide.typeText(home.Pane, "x")
	first.waitSize(t, 48, 40)
	second.waitSize(t, 49, 40)
	second.print(t, "right side")
	wide.waitScreen(right.Pane, "right side")
	first.print(t, "left side")
	phone.waitScreen(home.Pane, "left side")
	if phone.screen(right.Pane) != "" {
		t.Error("the phone got a tab it does not show")
	}
	// Turned to its side it shows both, still in the size of the other one.
	phone.must(api.MethodClientResize, api.Size{Cols: 90, Rows: 20}, nil)
	phone.waitScreen(right.Pane, "right side")
	second.waitSize(t, 49, 40)
}
