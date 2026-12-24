package state

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"
)

func TestMoveTabKeepsIDs(t *testing.T) {
	s := New()
	a := s.NewSpace("a", "")
	b := s.NewSpace("b", "host1")
	spA, _ := s.FindSpace(a)
	tab, err := s.NewTab(a, "t", "")
	mustOK(t, err)
	_, tb, _ := s.FindTab(tab)
	p, _ := s.SplitPane(tb.PaneIDs()[0], Right, 0)
	before := tb.PaneIDs()
	mustOK(t, s.MoveTab(tab, b, 0))
	valid(t, s)
	sp, tb2, err := s.FindTab(tab)
	mustOK(t, err)
	if sp.ID != b || sp.Host != "host1" || !reflect.DeepEqual(tb2.PaneIDs(), before) {
		t.Errorf("space %s panes %v want %v", sp.ID, tb2.PaneIDs(), before)
	}
	if _, _, err := s.FindPane(p); err != nil {
		t.Error(err)
	}
	if len(spA.Tabs) != 1 {
		t.Errorf("source tabs = %d", len(spA.Tabs))
	}
	if err := s.MoveTab(spA.Tabs[0].ID, b, 0); !errors.Is(err, ErrInvalid) {
		t.Errorf("moving the last tab: %v", err)
	}
}

func TestReorder(t *testing.T) {
	s := New()
	a, b, c := s.NewSpace("a", ""), s.NewSpace("b", ""), s.NewSpace("c", "")
	mustOK(t, s.MoveSpace(c, 0))
	mustOK(t, s.MoveSpace(a, 99))
	got := []ID{s.Spaces[0].ID, s.Spaces[1].ID, s.Spaces[2].ID}
	if !reflect.DeepEqual(got, []ID{c, b, a}) {
		t.Errorf("order %v", got)
	}
	mustOK(t, s.RenameSpace(a, "x"))
	if s.RenameSpace(a, " ") == nil || s.RenameSpace("nope", "x") == nil {
		t.Error("bad rename accepted")
	}
	valid(t, s)
}

func TestShortForms(t *testing.T) {
	s := New()
	s.NewSpace("a", "")
	b := s.NewSpace("b", "")
	spB, _ := s.FindSpace(b)
	p := spB.Tabs[0].PaneIDs()[0]
	if got := s.Short(p); got != "w2:p1" {
		t.Errorf("short = %q", got)
	}
	for _, in := range []string{"w2:p1", string(p)} {
		if id, err := s.Resolve(in); err != nil || id != p {
			t.Errorf("Resolve(%q) = %q, %v", in, id, err)
		}
	}
	if _, err := s.Resolve("w9"); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v", err)
	}
}

func TestGroups(t *testing.T) {
	s := New()
	sp := s.NewSpace("a", "")
	g, err := s.AddGroup(sp, "feature", "/x/wt", "feature")
	mustOK(t, err)
	t1, err := s.NewTab(sp, "w", g)
	mustOK(t, err)
	if _, err := s.NewTab(sp, "w", "gr_nope"); err == nil {
		t.Error("unknown group accepted")
	}
	mustOK(t, s.RemoveGroup(sp, g))
	if _, _, err := s.FindTab(t1); err == nil {
		t.Error("group tab survived")
	}
	valid(t, s)
}

func TestClientsFocusAndSize(t *testing.T) {
	s := New()
	sp := s.NewSpace("a", "")
	spp, _ := s.FindSpace(sp)
	tab := spp.Tabs[0]
	p1 := tab.PaneIDs()[0]
	p2, _ := s.SplitPane(p1, Right, 0)
	mustOK(t, s.Attach("c1", 100, 30))
	mustOK(t, s.Attach("c2", 60, 20))
	if tab.Cols != 60 || tab.Rows != 20 {
		t.Errorf("size %dx%d, last attached client should win", tab.Cols, tab.Rows)
	}
	mustOK(t, s.FocusPane("c1", p2))
	if tab.Cols != 100 {
		t.Errorf("focusing client should own size, got %d", tab.Cols)
	}
	if f, _ := s.FocusedPane("c2", tab.ID); f != p1 {
		t.Errorf("c2 focus moved to %s", f)
	}
	mustOK(t, s.SetSize("c2", 50, 10)) // not owner: tab unchanged
	if tab.Cols != 100 {
		t.Error("non-owner resize changed the tab")
	}
	mustOK(t, s.Touch("c2"))
	if tab.Cols != 50 || tab.Rows != 10 {
		t.Errorf("typing client should own size, got %dx%d", tab.Cols, tab.Rows)
	}
	valid(t, s)
	mustOK(t, s.ClosePane(p1)) // c2's focus moves to the sibling
	if f, _ := s.FocusedPane("c2", tab.ID); f != p2 {
		t.Errorf("c2 focus = %s", f)
	}
	mustOK(t, s.Detach("c2"))
	valid(t, s)
}

func TestClientFollowsClosedTab(t *testing.T) {
	s := New()
	sp := s.NewSpace("a", "")
	t2, _ := s.NewTab(sp, "b", "")
	mustOK(t, s.Attach("c", 80, 24))
	mustOK(t, s.SelectTab("c", t2))
	mustOK(t, s.CloseTab(t2))
	v, _ := s.View("c")
	spp, _ := s.FindSpace(sp)
	if v.Tab != spp.Tabs[0].ID {
		t.Errorf("view %+v", v)
	}
	mustOK(t, s.CloseSpace(sp))
	if v, _ := s.View("c"); v.Tab != "" || v.Pane != "" {
		t.Errorf("view %+v", v)
	}
	valid(t, s)
}

func TestEvents(t *testing.T) {
	s := New()
	s.NewSpace("a", "")
	seq := s.EventSeq
	sp := s.Spaces[0]
	mustOK(t, s.RenameSpace(sp.ID, "b"))
	ev, ok := s.EventsSince(seq)
	if !ok || len(ev) != 1 || ev[0].Kind != EvSpaceRenamed || ev[0].Seq != seq+1 {
		t.Errorf("events %+v ok=%v", ev, ok)
	}
	if ev, ok := s.EventsSince(s.EventSeq); !ok || len(ev) != 0 {
		t.Error("caught-up client should get nothing")
	}
	if _, ok := s.EventsSince(s.EventSeq + 1); ok {
		t.Error("future sequence accepted")
	}
	// After a restore the log is gone, so an old position needs a snapshot.
	data, _ := json.Marshal(s)
	var r Session
	mustOK(t, json.Unmarshal(data, &r))
	if _, ok := r.EventsSince(0); ok {
		t.Error("restored session claims old events")
	}
	r.NewSpace("c", "")
	if r.EventSeq <= s.EventSeq {
		t.Error("sequence restarted")
	}
	valid(t, &r)
}

func TestNotePane(t *testing.T) {
	s := New()
	s.NewSpace("a", "")
	pane := s.Spaces[0].Tabs[0].PaneIDs()[0]
	seq := s.EventSeq
	mustOK(t, s.NotePane(pane, EvPaneExited, 3))
	got, _ := s.EventsSince(seq)
	if len(got) != 1 || got[0].Kind != EvPaneExited || got[0].Pane != pane || got[0].Code != 3 {
		t.Errorf("events %+v", got)
	}
	if s.NotePane("nope", EvPaneExited, 0) == nil || s.NotePane(pane, EvTabMoved, 0) == nil {
		t.Error("bad note accepted")
	}
	valid(t, s)
}

func TestSetBorderMovesTheNearestSplitOnThatSide(t *testing.T) {
	s := New()
	s.NewSpace("a", "")
	tab := s.Spaces[0].Tabs[0]
	a := tab.PaneIDs()[0]
	c, _ := s.SplitPane(a, Right, 0)
	b, _ := s.SplitPane(a, Down, 0)
	for _, step := range []struct {
		pane ID
		side Direction
		x, y int // where pane c starts and where pane b starts
	}{{a, Right, 60, 12}, {b, Right, 60, 12}, {b, Up, 60, 18}, {c, Left, 60, 18}} {
		ratio := 0.75
		if err := s.SetBorder(step.pane, step.side, ratio); err != nil {
			t.Fatal(err)
		}
		got := map[ID]Rect{}
		for _, tile := range tab.Layout() {
			got[tile.Pane] = tile.Rect
		}
		if got[c].X != step.x || got[b].Y != step.y {
			t.Errorf("%v %v: %+v", step.pane, step.side, got)
		}
	}
	if err := s.SetBorder(c, Right, 0.5); !errors.Is(err, ErrInvalid) {
		t.Errorf("outer edge: %v", err)
	}
	f := tab.Frames(Framing{})[0]
	if f.Inner != (Rect{f.Rect.X + 1, f.Rect.Y + 1, f.Rect.W - 2, f.Rect.H - 2}) {
		t.Errorf("framed room: %+v", f)
	}
}

func TestZoomFollowsTheFocus(t *testing.T) {
	s := New()
	s.NewSpace("a", "")
	tab := s.Spaces[0].Tabs[0]
	a := tab.PaneIDs()[0]
	b, _ := s.SplitPane(a, Right, 0)
	if err := s.Attach("c1", 80, 24); err != nil {
		t.Fatal(err)
	}
	if err := s.ToggleZoom(a); err != nil {
		t.Fatal(err)
	}
	if err := s.FocusPane("c1", b); err != nil || tab.Zoomed != b {
		t.Errorf("zoomed %q, err %v", tab.Zoomed, err)
	}
}

func TestPinnedSpacesStayAbove(t *testing.T) {
	s := New()
	a, b := s.NewSpace("a", ""), s.NewSpace("b", "")
	c, d := s.NewSpace("c", ""), s.NewSpace("d", "host")
	order := func(want ...ID) {
		t.Helper()
		var got []ID
		for _, sp := range s.Spaces {
			got = append(got, sp.ID)
		}
		if !slices.Equal(got, want) {
			t.Errorf("order %v, want %v", got, want)
		}
		valid(t, s)
	}
	mustOK(t, s.PinSpace(c, true))
	mustOK(t, s.PinSpace(d, true))
	order(c, d, a, b)
	seq := s.EventSeq
	mustOK(t, s.PinSpace(d, true))
	if s.EventSeq != seq {
		t.Error("pinning twice reports a change")
	}

	// Moving across the border stops at it.
	mustOK(t, s.MoveSpace(c, 99))
	order(d, c, a, b)
	mustOK(t, s.MoveSpace(b, 0))
	order(d, c, b, a)
	mustOK(t, s.MoveSpace(c, -1))
	order(c, d, b, a)

	mustOK(t, s.PinSpace(c, false))
	order(d, c, b, a)
	if s.PinSpace("nope", true) == nil {
		t.Error("unknown space accepted")
	}

	// A restart keeps both, and a saved session without the field loads.
	data, err := json.Marshal(Capture(s, nil))
	mustOK(t, err)
	var saved Saved
	mustOK(t, json.Unmarshal(data, &saved))
	mustOK(t, saved.Check())
	if !saved.Session.Spaces[0].Pinned || saved.Session.Spaces[1].Pinned {
		t.Errorf("saved %s", data)
	}
}
