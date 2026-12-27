package client

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// wantView compares what the client believes to look at with the session.
func wantView(t *testing.T, what string, c *Client, active state.ID, shown []state.ID, all ...state.ID) {
	t.Helper()
	ok := func() bool {
		if err := c.Sync(); err != nil {
			t.Fatal(err)
		}
		sp, tab := c.Tab()
		if tab == nil || tab.ID != active || c.Stack() != tab.Stack || tab.Terminal() != c.Focused() || !slices.Equal(c.Shown(), shown) {
			return false
		}
		var got []state.ID
		for _, st := range sp.Stacks() {
			got = append(got, c.ActiveTab(st.ID))
		}
		return slices.Equal(got, all)
	}
	if !testutil.Wait(deadline, ok) {
		t.Fatalf("%s: view %+v, want %s in %v and %v", what, c.view, active, all, shown)
	}
}

func TestViewFollowsEveryChangeOfTheStacks(t *testing.T) {
	s, c := attach(t, oneSpace)
	settle(t, c)
	sp, tab := c.Tab()
	space, a := sp.ID, tab.ID
	do := func(fn func(*state.Session) error) {
		t.Helper()
		s.Change(func(st *state.Session) {
			t.Helper()
			if err := fn(st); err != nil {
				t.Error(err)
			}
		})
	}
	stack := func(st *state.Session, tab state.ID) state.ID { _, tb, _ := st.FindTab(tab); return tb.Stack }
	var b, d, other state.ID
	do(func(st *state.Session) (err error) {
		b, err = st.SplitStack(stack(st, a), state.Right, 0, "", "")
		return err
	})
	wantView(t, "split", c, a, []state.ID{a, b}, a, b)
	do(func(st *state.Session) (err error) { d, err = st.NewTabIn(stack(st, b), "", ""); return err })
	wantView(t, "new tab", c, a, []state.ID{a, b}, a, b)
	do(func(st *state.Session) error { return st.SelectTab("c1", d) })
	wantView(t, "tab of the other stack", c, d, []state.ID{a, d}, a, d)
	do(func(st *state.Session) error { return st.ZoomStacks(space, true) })
	wantView(t, "zoom", c, d, []state.ID{d}, a, d)
	do(func(st *state.Session) error { return st.SelectStack("c1", stack(st, a)) })
	wantView(t, "other stack while zoomed", c, a, []state.ID{a}, a, d)
	do(func(st *state.Session) error { return st.ZoomStacks(space, false) })
	wantView(t, "zoom ended", c, a, []state.ID{a, d}, a, d)
	do(func(st *state.Session) error { return st.MoveTabTo(a, stack(st, b), 0) })
	wantView(t, "moved into the other stack", c, a, []state.ID{a}, a)
	do(func(st *state.Session) error { return st.MoveTabBeside(d, stack(st, a), state.Up, 0) })
	wantView(t, "moved above", c, a, []state.ID{d, a}, d, a)

	do(func(st *state.Session) error {
		o, err := st.FindSpace(st.NewSpace("two", ""))
		if err != nil {
			return err
		}
		other = o.Tabs[0].ID
		return st.SelectTab("c1", other)
	})
	wantView(t, "other space", c, other, []state.ID{other}, other)
	do(func(st *state.Session) error { return st.SelectSpace("c1", space) })
	wantView(t, "back", c, a, []state.ID{d, a}, d, a)
	do(func(st *state.Session) error { return st.CloseTab(d) })
	wantView(t, "stack closed", c, a, []state.ID{a}, a)
	do(func(st *state.Session) error { return st.CloseTab(a) })
	wantView(t, "the next tab", c, b, []state.ID{b}, b)
	do(func(st *state.Session) error { return st.CloseSpace(space) })
	wantView(t, "space closed", c, other, []state.ID{other}, other)
}

// Whoever shows one tab at a time still knows the active ones of all stacks.
func TestOneTabAtATime(t *testing.T) {
	_, c := attach(t, func(s *state.Session) {
		sp, _ := s.FindSpace(s.NewSpace("one", ""))
		_, _ = s.SplitStack(sp.Tabs[0].Stack, state.Right, 0, "", "")
	})
	settle(t, c)
	sp, _ := c.Tab()
	a, b := sp.Tabs[0].ID, sp.Tabs[1].ID
	wantView(t, "wide", c, a, []state.ID{a, b}, a, b)
	c.SendLatest("size", api.MethodClientResize, api.Size{Cols: 40, Rows: 50, OneTab: true})
	wantView(t, "narrow", c, a, []state.ID{a}, a, b)
	testutil.WaitFor(t, deadline, "the size", func() bool {
		sp, tab := c.Tab()
		return c.Sync() == nil && sp.OneTab && tab.Cols == 40 && tab.Rows == 50
	})
	c.Act(api.MethodStackFocus, api.Target{ID: sp.Tabs[1].Stack})
	wantView(t, "the other stack", c, b, []state.ID{b}, a, b)
}

// A server from before there were stacks has none in its spaces and names none
// in its events.
func TestServerWithoutStacks(t *testing.T) {
	const old = `{"seq":5,"panes":[],"agent_status":{},"view":{"client":"c1","space":"sp_1","tab":"tb_4","pane":"pn_5"},"spaces":[
		{"id":"sp_1","name":"a","tabs":[{"id":"tb_2","name":"","root":{"pane":{"id":"pn_3"}},"cols":80,"rows":24},
			{"id":"tb_4","name":"","root":{"pane":{"id":"pn_5"}},"cols":100,"rows":30}]},
		{"id":"sp_6","name":"b","tabs":[{"id":"tb_7","name":"","root":{"pane":{"id":"pn_8"}},"cols":80,"rows":24}]}]}`
	c := None()
	for range 2 { // every state gives the stacks the same names
		if err := c.setState(json.RawMessage(old)); err != nil {
			t.Fatal(err)
		}
		sp, tab := c.Tab()
		stacks := sp.Stacks()
		if len(stacks) != 1 || stacks[0].ID != "st_1" || stacks[0].Content != (state.Rect{W: 100, H: 30}) || tab.Cols != 100 ||
			len(sp.StackTabs("st_1")) != 2 || c.Stack() != "st_1" || c.ActiveTab("st_1") != "tb_4" || !slices.Equal(c.Shown(), []state.ID{"tb_4"}) {
			t.Fatalf("stacks %+v, view %+v", stacks, c.view)
		}
	}
	params, _ := json.Marshal(api.Event{Client: "c1", Space: "sp_6", Tab: "tb_7", Pane: "pn_8"})
	c.takeEvent(&proto.Message{Kind: proto.KindEvent, Seq: 6, Method: state.EvClientView, Params: params})
	if c.want != 0 || c.Focused() != "pn_8" || c.ActiveTab(c.Stack()) != "tb_7" || !slices.Equal(c.Shown(), []state.ID{"tb_7"}) {
		t.Errorf("view %+v", c.view)
	}
}
