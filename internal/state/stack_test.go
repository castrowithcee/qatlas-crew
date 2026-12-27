package state

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"
)

// threeStacks is a space of 120x40 cells with three stacks side by side, each
// with one tab.
func threeStacks(t *testing.T) (s *Session, sp *Space, tabs []ID) {
	t.Helper()
	s = New()
	sp, err := s.FindSpace(s.NewSpace("a", ""))
	mustOK(t, err)
	mustOK(t, s.Attach("c", 120, 40))
	for range 2 {
		_, err := s.SplitStack(sp.Tabs[len(sp.Tabs)-1].Stack, Right, 0, "", "")
		mustOK(t, err)
	}
	for _, tab := range sp.Tabs {
		tabs = append(tabs, tab.ID)
	}
	valid(t, s)
	return s, sp, tabs
}

func stackOf(t *testing.T, s *Session, tab ID) ID {
	t.Helper()
	_, tb, err := s.FindTab(tab)
	mustOK(t, err)
	return tb.Stack
}

func wantStacks(t *testing.T, sp *Space, want ...Rect) {
	t.Helper()
	var got []Rect
	for _, st := range sp.Stacks() {
		got = append(got, st.Rect)
	}
	if !slices.Equal(got, want) {
		t.Errorf("stacks %v, want %v", got, want)
	}
}

func wantShown(t *testing.T, s *Session, c ClientID, active ID, shown ...ID) {
	t.Helper()
	v, err := s.View(c)
	mustOK(t, err)
	got, err := s.ShownTabs(c)
	mustOK(t, err)
	if v.Tab != active || !slices.Equal(got, shown) || v.Stack != stackOf(t, s, active) {
		t.Errorf("%s is at %s and sees %v, want %s and %v", c, v.Tab, got, active, shown)
	}
}

func tabIDs(tabs []*Tab) (ids []ID) {
	for _, t := range tabs {
		ids = append(ids, t.ID)
	}
	return ids
}

func TestSplitStackOnEverySide(t *testing.T) {
	for d, want := range map[Direction][]Rect{
		Left:  {{0, 0, 40, 24}, {40, 0, 40, 24}},
		Right: {{0, 0, 40, 24}, {40, 0, 40, 24}},
		Up:    {{0, 0, 80, 12}, {0, 12, 80, 12}},
		Down:  {{0, 0, 80, 12}, {0, 12, 80, 12}},
	} {
		s, old, _ := newTab(t)
		g, err := s.AddGroup(s.Spaces[0].ID, "g", "", "")
		mustOK(t, err)
		id, err := s.SplitStack(old.Stack, d, 0, "n", g)
		mustOK(t, err)
		valid(t, s)
		sp, tab, err := s.FindTab(id)
		mustOK(t, err)
		wantStacks(t, sp, want...)
		at := slices.IndexFunc(sp.Stacks(), func(st Stack) bool { return st.ID == tab.Stack })
		if (at == 1) != d.after() || tab.Name != "n" || tab.Group != g || len(tab.PaneIDs()) != 1 {
			t.Errorf("side %d: tab %+v in stack %d", d, tab, at)
		}
	}
	s, tab, _ := newTab(t)
	if _, err := s.SplitStack(tab.Stack, 9, 0, "", ""); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad side: %v", err)
	}
	seq := s.EventSeq
	if _, err := s.SplitStack(tab.Stack, Left, 0, "", "gr_9"); !errors.Is(err, ErrNotFound) || s.EventSeq != seq {
		t.Errorf("bad group: %v", err)
	}
	if _, err := s.SplitStack(tab.ID, Left, 0, "", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("no stack: %v", err)
	}
}

func TestLastTabOfAStackRemovesIt(t *testing.T) {
	s, sp, tabs := threeStacks(t)
	mustOK(t, s.SelectTab("c", tabs[2]))
	mustOK(t, s.SelectTab("c", tabs[0]))
	mustOK(t, s.SelectTab("c", tabs[1]))
	seq := s.EventSeq
	stack := stackOf(t, s, tabs[1])
	mustOK(t, s.CloseTab(tabs[1]))
	valid(t, s)
	wantStacks(t, sp, Rect{0, 0, 60, 40}, Rect{60, 0, 60, 40})
	wantShown(t, s, "c", tabs[0], tabs[0], tabs[2]) // the one used before, not the next one
	var kinds []string
	events, _ := s.EventsSince(seq)
	for _, e := range events {
		kinds = append(kinds, e.Kind)
	}
	if want := []string{EvTabClosed, EvStackClosed, EvStacksChanged, EvTabResized, EvTabResized}; !slices.Equal(kinds, want) ||
		events[1].Stack != stack {
		t.Errorf("events %+v", events)
	}
	mustOK(t, s.CloseTab(tabs[0]))
	mustOK(t, s.CloseTab(tabs[2]))
	if len(s.Spaces) != 0 {
		t.Error("the space outlives its last stack")
	}
	valid(t, s)
}

func TestDraggedStacksKeepTheirSizes(t *testing.T) {
	s, sp, tabs := threeStacks(t)
	first, last := stackOf(t, s, tabs[0]), stackOf(t, s, tabs[2])
	b := sp.Borders()[0]
	if len(sp.Borders()) != 2 || b.Stack != first || b.Side != Right || b.Pane != "" {
		t.Fatalf("borders %+v", sp.Borders())
	}
	mustOK(t, s.SetStackBorder(b.Stack, b.Side, 0.25)) // of the first two or of all
	got := sp.Stacks()
	if got[0].Rect.W == 40 || got[2].Rect.W != 40 {
		t.Fatalf("stacks %+v", got)
	}
	mustOK(t, s.CloseTab(tabs[2]))
	wantStacks(t, sp, got[0].Rect, Rect{got[0].Rect.W, 0, 120 - got[0].Rect.W, 40})
	mustOK(t, s.EvenStacks(first, 0))
	wantStacks(t, sp, Rect{0, 0, 60, 40}, Rect{60, 0, 60, 40})
	for _, err := range []error{s.SetStackBorder(first, 0, 0.5), s.SetStackBorder(first, Up, 0.5), s.EvenStacks(first, 9)} {
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("bad border: %v", err)
		}
	}
	if err := s.EvenStacks(last, 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("closed stack: %v", err)
	}
	valid(t, s)
}

func TestClientsHaveTheirOwnActiveTabs(t *testing.T) {
	s, sp, tabs := threeStacks(t)
	first := stackOf(t, s, tabs[0])
	more, err := s.NewTabIn(first, "", "")
	mustOK(t, err)
	mustOK(t, s.Attach("d", 100, 30))
	mustOK(t, s.SelectTab("c", more))
	mustOK(t, s.SelectTab("d", tabs[2]))
	wantShown(t, s, "c", more, more, tabs[1], tabs[2])
	wantShown(t, s, "d", tabs[2], tabs[0], tabs[1], tabs[2])
	mustOK(t, s.SelectStack("c", stackOf(t, s, tabs[1])))
	wantShown(t, s, "c", tabs[1], more, tabs[1], tabs[2])

	// A new tab goes into the stack of the client that acted last.
	added, err := s.NewTab(sp.ID, "", "")
	mustOK(t, err)
	if stackOf(t, s, added) != stackOf(t, s, tabs[1]) {
		t.Error("the new tab is in another stack")
	}
	other := s.NewSpace("b", "")
	mustOK(t, s.SelectSpace("c", other))
	mustOK(t, s.SelectSpace("c", sp.ID))
	wantShown(t, s, "c", tabs[1], more, tabs[1], tabs[2])
	if s.SelectStack("c", "st_99") == nil {
		t.Error("unknown stack accepted")
	}
}

func TestClosedTabGivesWayToItsNeighbourInTheStack(t *testing.T) {
	s, _, tabs := threeStacks(t)
	stack := stackOf(t, s, tabs[1])
	left, err := s.NewTabIn(stack, "", "")
	mustOK(t, err)
	if _, err = s.NewTabIn(stackOf(t, s, tabs[0]), "", ""); err != nil { // between them in the space
		t.Fatal(err)
	}
	closed, err := s.NewTabIn(stack, "", "")
	mustOK(t, err)
	mustOK(t, s.SelectTab("c", closed))
	mustOK(t, s.CloseTab(closed))
	wantShown(t, s, "c", left, tabs[0], left, tabs[2])
	mustOK(t, s.SelectTab("c", tabs[1]))
	mustOK(t, s.CloseTab(tabs[1]))
	wantShown(t, s, "c", left, tabs[0], left, tabs[2])
	valid(t, s)
}

func TestMoveTabBetweenStacks(t *testing.T) {
	s, sp, tabs := threeStacks(t)
	mustOK(t, s.Attach("d", 100, 30))
	mustOK(t, s.SelectTab("d", tabs[2]))
	mustOK(t, s.SelectTab("c", tabs[0]))
	pane := sp.Tabs[0].PaneIDs()[0]
	target := stackOf(t, s, tabs[1])
	mustOK(t, s.MoveTabTo(tabs[0], target, 0))
	valid(t, s)
	if got := tabIDs(sp.StackTabs(target)); !slices.Equal(got, []ID{tabs[0], tabs[1]}) {
		t.Errorf("order %v", got)
	}
	wantStacks(t, sp, Rect{0, 0, 60, 40}, Rect{60, 0, 60, 40})
	wantShown(t, s, "c", tabs[0], tabs[0], tabs[2]) // follows the tab
	wantShown(t, s, "d", tabs[2], tabs[1], tabs[2]) // stays at its own
	mustOK(t, s.MoveTabTo(tabs[0], target, 9))
	if got := tabIDs(sp.StackTabs(target)); !slices.Equal(got, []ID{tabs[1], tabs[0]}) {
		t.Errorf("order %v", got)
	}

	mustOK(t, s.MoveTabBeside(tabs[0], target, Down, 0.25))
	valid(t, s)
	wantStacks(t, sp, Rect{0, 0, 60, 30}, Rect{0, 30, 60, 10}, Rect{60, 0, 60, 40})
	if tab := sp.tab(tabs[0]); tab.Cols != 59 || tab.Rows != 9 {
		t.Errorf("the tab below is %dx%d, want one row for the tabs and a column for the line", tab.Cols, tab.Rows)
	}
	wantShown(t, s, "c", tabs[0], tabs[1], tabs[0], tabs[2])
	if _, tab, err := s.FindPane(pane); err != nil || tab.ID != tabs[0] {
		t.Errorf("pane %s is in %v, %v", pane, tab, err)
	}
	seq := s.EventSeq
	if err := s.MoveTabBeside(tabs[0], stackOf(t, s, tabs[0]), Up, 0); !errors.Is(err, ErrInvalid) || s.EventSeq != seq {
		t.Errorf("only tab beside its own stack: %v", err)
	}
}

func TestMoveTabToAStackOfAnotherSpace(t *testing.T) {
	s, sp, tabs := threeStacks(t)
	other, err := s.FindSpace(s.NewSpace("b", ""))
	mustOK(t, err)
	alone := other.Tabs[0]
	mustOK(t, s.SelectTab("c", tabs[1]))
	for _, err := range []error{s.MoveTabTo(alone.ID, stackOf(t, s, tabs[0]), 0),
		s.MoveTabBeside(alone.ID, stackOf(t, s, tabs[0]), Left, 0)} {
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("last tab of a space: %v", err)
		}
	}
	g, err := s.AddGroup(sp.ID, "g", "", "")
	mustOK(t, err)
	mustOK(t, s.SetTabGroup(tabs[1], g))
	mustOK(t, s.MoveTabBeside(tabs[1], alone.Stack, Left, 0))
	valid(t, s)
	wantShown(t, s, "c", tabs[1], tabs[1], alone.ID)
	if _, tab, _ := s.FindTab(tabs[1]); tab.Group != "" || len(sp.Stacks()) != 2 {
		t.Errorf("tab %+v, %d stacks left", tab, len(sp.Stacks()))
	}
}

// Every tab has the size of its stack, and the space that of the client that
// acted last in it.
func TestHiddenTabsHaveTheSizeOfTheirStack(t *testing.T) {
	s, sp, tabs := threeStacks(t)
	hidden, err := s.NewTabIn(stackOf(t, s, tabs[2]), "", "")
	mustOK(t, err)
	mustOK(t, s.Attach("d", 90, 30))
	size := func(what string, cols, rows int, cell Cell) {
		t.Helper()
		valid(t, s)
		for _, id := range append(slices.Clone(tabs), hidden) {
			tab := sp.tab(id)
			if cols := cols - lineBeside(sp, tab.Stack); tab.Cols != cols || tab.Rows != rows || tab.Cell() != cell {
				t.Errorf("%s: tab %s is %dx%d, want %dx%d", what, id, tab.Cols, tab.Rows, cols, rows)
			}
		}
	}
	size("attached last", 30, 30, Cell{})
	mustOK(t, s.SetSize("c", 60, 20))
	size("only looks on", 30, 30, Cell{})
	mustOK(t, s.SelectTab("c", tabs[1]))
	mustOK(t, s.SetCell("c", Cell{Width: 9, Height: 18}))
	size("acts", 20, 20, Cell{Width: 9, Height: 18})
	mustOK(t, s.Detach("c"))
	mustOK(t, s.Detach("d"))
	size("nobody is left", 20, 20, Cell{})
}

func TestSpacesSavedBeforeStacksGetOne(t *testing.T) {
	const saved = `{"names":true,"session":{"id":"se_1","next_id":8,"recent":["pn_7"],"spaces":[{"id":"sp_2","name":"a",
		"groups":[{"id":"gr_8","name":"g"}],"tabs":[
		{"id":"tb_3","name":"x","root":{"pane":{"id":"pn_4"}},"cols":80,"rows":24},
		{"id":"tb_5","name":"","group":"gr_8","zoomed":"pn_7","cols":100,"rows":30,"root":{"axis":1,"ratio":0.5,
			"first":{"pane":{"id":"pn_6"}},"second":{"pane":{"id":"pn_7","name":"p"}}}}]}]}}`
	var v Saved
	mustOK(t, json.Unmarshal([]byte(saved), &v))
	mustOK(t, v.Check())
	s := v.Session
	sp := s.Spaces[0]
	wantStacks(t, sp, Rect{0, 0, 100, 30}) // that of the tab used last
	stack := sp.Stacks()[0].ID
	if got := tabIDs(sp.StackTabs(stack)); !slices.Equal(got, []ID{"tb_3", "tb_5", "tb_a"}) || sp.Tabs[1].Group != "gr_8" ||
		sp.Tabs[2].Group != "gr_8" || sp.Tabs[2].Name != "p" || sp.Tabs[2].Pane("pn_7").Name != "p" {
		t.Errorf("tabs %v", got)
	}
	if id := s.newID(prefixTab); id == stack || s.Short(stack) != "w1:s1" {
		t.Errorf("stack %s, next ID %s", stack, id)
	}
	mustOK(t, s.Attach("c", 100, 30))
	valid(t, s)
	wantShown(t, s, "c", "tb_a", "tb_a")

	for name, broken := range map[string]string{
		"no tab":       `{"session":{"id":"se_1","next_id":9,"spaces":[{"id":"sp_2","name":"a","tabs":[]}]}}`,
		"no panes":     `{"session":{"id":"se_1","next_id":9,"spaces":[{"id":"sp_2","name":"a","tabs":[{"id":"tb_3"}]}]}}`,
		"nothing":      `{"session":{"id":"se_1","next_id":9,"spaces":[null]}}`,
		"empty stack":  `{"session":{"id":"se_1","next_id":9,"spaces":[{"id":"sp_2","name":"a","root":{"stack":"st_5"},"cols":9,"rows":9,"tabs":[{"id":"tb_3","root":{"pane":{"id":"pn_4"}}}]}]}}`,
		"pane as root": `{"session":{"id":"se_1","next_id":9,"spaces":[{"id":"sp_2","name":"a","root":{"pane":{"id":"pn_5"}},"tabs":[{"id":"tb_3","root":{"pane":{"id":"pn_4"}}}]}]}}`,
		"huge":         `{"session":{"id":"se_1","next_id":9,"spaces":[{"id":"sp_2","name":"a","root":{"stack":"st_5"},"cols":99999,"rows":99999,"tabs":[{"id":"tb_3","stack":"st_5","root":{"pane":{"id":"pn_4"}}}]}]}}`,
	} {
		var v Saved
		mustOK(t, json.Unmarshal([]byte(broken), &v))
		if err := v.Check(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestStacksOutliveARestart(t *testing.T) {
	s, sp, tabs := threeStacks(t)
	mustOK(t, s.SetStackBorder(stackOf(t, s, tabs[0]), Right, 0.3))
	more, err := s.NewTabIn(stackOf(t, s, tabs[0]), "", "")
	mustOK(t, err)
	mustOK(t, s.SelectTab("c", more))
	mustOK(t, s.SelectTab("c", tabs[2]))
	data, err := json.Marshal(Capture(s, nil))
	mustOK(t, err)
	var v Saved
	mustOK(t, json.Unmarshal(data, &v))
	mustOK(t, v.Check())
	if !reflect.DeepEqual(v.Session.Spaces[0].Stacks(), sp.Stacks()) {
		t.Errorf("stacks %+v, want %+v", v.Session.Spaces[0].Stacks(), sp.Stacks())
	}
	again, err := json.Marshal(Capture(v.Session, nil))
	mustOK(t, err)
	if string(again) != string(data) {
		t.Error("loading changed the session")
	}
	mustOK(t, v.Session.Attach("n", 120, 40))
	wantShown(t, v.Session, "n", tabs[2], more, tabs[1], tabs[2])
}

func TestStackBelowTheTopHasARowForItsTabs(t *testing.T) {
	for r, want := range map[Rect]Rect{
		{5, 0, 40, 10}: {5, 0, 40, 10}, {0, 10, 40, 10}: {0, 11, 40, 9}, {0, 10, 40, 2}: {0, 11, 40, 1},
		{0, 10, 40, 1}: {0, 10, 40, 1}, {0, 10, 40, 0}: {0, 10, 40, 1}, {3, 0, 0, 0}: {3, 0, 1, 1},
	} {
		if got := r.belowTabs(); got != want {
			t.Errorf("%+v gives %+v, want %+v", r, got, want)
		}
	}
	s, tab, _ := newTab(t)
	mustOK(t, s.Attach("c", 80, 3))
	for range 4 { // more than there are rows
		_, err := s.SplitStack(tab.Stack, Down, 0, "", "")
		mustOK(t, err)
	}
	valid(t, s)
}

// lineBeside is the column a stack leaves for the line to one on its right.
func lineBeside(sp *Space, stack ID) int {
	for _, st := range sp.Stacks() {
		if st.ID == stack && st.Rect.X+st.Rect.W < sp.Cols {
			return 1
		}
	}
	return 0
}

// wantTabSizes takes the width with that column.
func wantTabSizes(t *testing.T, sp *Space, cols, rows int) {
	t.Helper()
	for _, tab := range sp.Tabs {
		if cols := cols - lineBeside(sp, tab.Stack); tab.Cols != cols || tab.Rows != rows {
			t.Errorf("tab %s is %dx%d, want %dx%d", tab.ID, tab.Cols, tab.Rows, cols, rows)
		}
	}
}

func TestZoomShowsTheActiveStackOfEachClient(t *testing.T) {
	s, sp, tabs := threeStacks(t)
	mustOK(t, s.Attach("d", 100, 30))
	mustOK(t, s.SelectTab("d", tabs[0]))
	mustOK(t, s.SelectTab("c", tabs[1]))
	mustOK(t, s.ZoomStacks(sp.ID, true))
	valid(t, s)
	wantTabSizes(t, sp, 120, 40)
	wantStacks(t, sp, Rect{0, 0, 120, 40}, Rect{0, 0, 120, 40}, Rect{0, 0, 120, 40})
	wantShown(t, s, "c", tabs[1], tabs[1])
	wantShown(t, s, "d", tabs[0], tabs[0])
	if len(sp.Borders()) != 0 {
		t.Error("borders of stacks out of sight")
	}
	if id, ok := sp.Neighbor(stackOf(t, s, tabs[1]), Right); !ok || id != stackOf(t, s, tabs[2]) {
		t.Errorf("neighbor %s", id)
	}
	if id, ok := sp.Neighbor(stackOf(t, s, tabs[2]), Right); ok {
		t.Errorf("neighbor %s past the edge", id)
	}
	mustOK(t, s.SelectStack("c", stackOf(t, s, tabs[2])))
	wantShown(t, s, "c", tabs[2], tabs[2])
	if active, err := s.ActiveTabs("c"); err != nil || !slices.Equal(active, tabs) {
		t.Errorf("active %v, %v", active, err)
	}

	data, err := json.Marshal(Capture(s, nil))
	mustOK(t, err)
	var v Saved
	mustOK(t, json.Unmarshal(data, &v))
	mustOK(t, v.Check())
	if !v.Session.Spaces[0].Zoomed {
		t.Error("a restart ends the zoom")
	}

	mustOK(t, s.ZoomStacks(sp.ID, false))
	wantTabSizes(t, sp, 40, 40)
	wantShown(t, s, "c", tabs[2], tabs...)
}

func TestZoomEndsWithASplitAndTheLastButOneStack(t *testing.T) {
	s, sp, tabs := threeStacks(t)
	more, err := s.NewTabIn(stackOf(t, s, tabs[0]), "", "")
	mustOK(t, err)
	for what, split := range map[string]func() error{
		"new tab":   func() error { _, err := s.SplitStack(stackOf(t, s, tabs[0]), Down, 0, "", ""); return err },
		"moved tab": func() error { return s.MoveTabBeside(more, stackOf(t, s, tabs[0]), Up, 0) },
	} {
		mustOK(t, s.ZoomStacks(sp.ID, true))
		mustOK(t, split())
		valid(t, s)
		if sp.Zoomed {
			t.Errorf("%s: still zoomed", what)
		}
	}
	mustOK(t, s.ZoomStacks(sp.ID, true))
	for len(sp.Tabs) > 2 {
		mustOK(t, s.CloseTab(sp.Tabs[0].ID))
		valid(t, s)
		if !sp.Zoomed {
			t.Fatalf("not zoomed with %d stacks", len(sp.Stacks()))
		}
	}
	mustOK(t, s.CloseTab(sp.Tabs[0].ID))
	valid(t, s)
	seq := s.EventSeq
	mustOK(t, s.ZoomStacks(sp.ID, true)) // nothing to show alone
	if sp.Zoomed || s.EventSeq != seq {
		t.Error("the only stack is zoomed")
	}
}

// A narrow client sees one tab whoever decides the size, and once it does, every
// tab has all of its room.
func TestNarrowAndWideClientInOneSpace(t *testing.T) {
	s, sp, tabs := threeStacks(t)
	mustOK(t, s.Join("n", 40, 50))
	mustOK(t, s.SetOneTab("n", true))
	mustOK(t, s.Front("n"))
	mustOK(t, s.SelectTab("c", tabs[0]))
	wantTabSizes(t, sp, 40, 40)
	wantShown(t, s, "c", tabs[0], tabs...)
	mustOK(t, s.SelectTab("n", tabs[1]))
	valid(t, s)
	wantTabSizes(t, sp, 40, 50)
	wantShown(t, s, "n", tabs[1], tabs[1])
	wantShown(t, s, "c", tabs[0], tabs[0])

	mustOK(t, s.Touch("c"))
	valid(t, s)
	wantTabSizes(t, sp, 40, 40)
	wantShown(t, s, "n", tabs[1], tabs[1])
	wantShown(t, s, "c", tabs[0], tabs...)

	seq := s.EventSeq
	mustOK(t, s.SetOneTab("n", false)) // turned, but others decide the size
	wantShown(t, s, "n", tabs[1], tabs...)
	if events, _ := s.EventsSince(seq); len(events) != 1 || events[0].Kind != EvClientView || events[0].Client != "n" {
		t.Errorf("events %+v", events)
	}
	mustOK(t, s.SetOneTab("c", true))
	wantTabSizes(t, sp, 120, 40)
	mustOK(t, s.Detach("c"))
	mustOK(t, s.Touch("n"))
	valid(t, s)
	if sp.Alone() {
		t.Error("the space keeps to one tab for a client that has gone")
	}
}

func TestSwapStacks(t *testing.T) {
	s, sp, tabs := threeStacks(t)
	mustOK(t, s.SetStackBorder(stackOf(t, s, tabs[0]), Right, 0.25))
	before := sp.Stacks()
	mustOK(t, s.SelectTab("c", tabs[0]))
	mustOK(t, s.SwapStacks(before[0].ID, before[2].ID))
	valid(t, s)
	after := sp.Stacks()
	if after[0].ID != before[2].ID || after[2].ID != before[0].ID || after[0].Rect != before[0].Rect {
		t.Errorf("stacks %+v, were %+v", after, before)
	}
	wantShown(t, s, "c", tabs[0], tabs[2], tabs[1], tabs[0])
	other, err := s.FindSpace(s.NewSpace("b", ""))
	mustOK(t, err)
	if err := s.SwapStacks(before[0].ID, other.Tabs[0].Stack); !errors.Is(err, ErrInvalid) {
		t.Errorf("another space: %v", err)
	}
}

func TestSelectLastStack(t *testing.T) {
	s, _, tabs := threeStacks(t)
	more, err := s.NewTabIn(stackOf(t, s, tabs[1]), "", "")
	mustOK(t, err)
	mustOK(t, s.SelectTab("c", tabs[0]))
	mustOK(t, s.SelectTab("c", tabs[1]))
	mustOK(t, s.SelectTab("c", more)) // in the same stack
	mustOK(t, s.SelectLastStack("c"))
	wantShown(t, s, "c", tabs[0], tabs[0], more, tabs[2])
	mustOK(t, s.SelectLastStack("c"))
	wantShown(t, s, "c", more, tabs[0], more, tabs[2])
}
