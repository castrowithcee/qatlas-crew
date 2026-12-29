package state

import (
	"encoding/json"
	"math/rand/v2"
	"slices"
	"testing"
)

// fuzzer applies random operations and checks the model rules after each one.
type fuzzer struct {
	t   *testing.T
	s   *Session
	rnd *rand.Rand
	ids map[ID]bool // every ID ever handed out
}

func (f *fuzzer) pick(ids []ID) ID {
	if len(ids) == 0 || f.rnd.IntN(25) == 0 {
		return "missing" // unknown IDs must fail cleanly
	}
	return ids[f.rnd.IntN(len(ids))]
}

func (f *fuzzer) all() (spaces, tabs, panes, groups []ID) {
	for _, sp := range f.s.Spaces {
		spaces = append(spaces, sp.ID)
		for _, g := range sp.Groups {
			groups = append(groups, g.ID)
		}
		for _, t := range sp.Tabs {
			tabs = append(tabs, t.ID)
			if t.Kind == KindTerminal {
				panes = append(panes, t.Pane.ID)
			}
		}
	}
	return
}

var clients = []ClientID{"c1", "c2", "c3"}

// opCtx holds the objects an operation may pick from.
type opCtx struct {
	sp, tb, pn, gr, st []ID
	c                  ClientID
	dir                Direction
}

var ops = []func(f *fuzzer, x *opCtx){
	func(f *fuzzer, x *opCtx) {
		if len(x.sp) < 4 {
			f.s.NewSpace("", "")
		}
	},
	func(f *fuzzer, x *opCtx) { _ = f.s.CloseSpace(f.pick(x.sp)) },
	func(f *fuzzer, x *opCtx) { _ = f.s.MoveSpace(f.pick(x.sp), f.rnd.IntN(5)-1) },
	func(f *fuzzer, x *opCtx) { _ = f.s.PinSpace(f.pick(x.sp), f.rnd.IntN(2) == 0) },
	func(f *fuzzer, x *opCtx) { _, _ = f.s.NewTab(f.pick(x.sp), "", "") },
	func(f *fuzzer, x *opCtx) { _ = f.s.CloseTab(f.pick(x.tb)) },
	func(f *fuzzer, x *opCtx) { f.moveTab(f.pick(x.tb), f.pick(x.sp), f.rnd.IntN(5)-1) },
	split, split, split, split, tabFrom, tabFrom, tabOf, tabOf, tabOf,
	mirror, mirror, mirror, mirror, touchPane, restart,
	splitStack, splitStack, splitStack, moveToStack, moveToStack, moveBeside, moveBeside,
	func(f *fuzzer, x *opCtx) { _, _ = f.s.NewTabIn(f.pick(x.st), "", "") },
	func(f *fuzzer, x *opCtx) { _ = f.s.CloseTab(f.pick(x.tb)) },
	func(f *fuzzer, x *opCtx) { _ = f.s.SelectStack(x.c, f.pick(x.st)) },
	func(f *fuzzer, x *opCtx) { _ = f.s.SetStackBorder(f.pick(x.st), x.dir, f.rnd.Float64()*1.4-0.2) },
	func(f *fuzzer, x *opCtx) { _ = f.s.EvenStacks(f.pick(x.st), Direction(f.rnd.IntN(5))) },
	func(f *fuzzer, x *opCtx) { _ = f.s.SwapStacks(f.pick(x.st), f.pick(x.st)) },
	func(f *fuzzer, x *opCtx) { _ = f.s.SelectLastStack(x.c) },
	func(f *fuzzer, x *opCtx) { _ = f.s.ZoomStacks(f.pick(x.sp), f.rnd.IntN(3) > 0) },
	func(f *fuzzer, x *opCtx) { _ = f.s.SetOneTab(x.c, f.rnd.IntN(2) == 0) },
	func(f *fuzzer, x *opCtx) { _ = f.s.SetCell(x.c, Cell{Width: f.rnd.IntN(3), Height: 2}) },
	func(f *fuzzer, x *opCtx) { _ = f.s.ClosePane(f.pick(x.pn)) },
	func(f *fuzzer, x *opCtx) { _ = f.s.ClosePane(f.pick(x.pn)) },
	func(f *fuzzer, x *opCtx) { _ = f.s.SwapPanes(f.pick(x.pn), f.pick(x.pn)) },
	movePane, movePane, movePane,
	func(f *fuzzer, x *opCtx) { _ = f.s.FocusLast(x.c) },
	func(f *fuzzer, x *opCtx) { _ = f.s.SetStackRatio(f.pick(x.st), f.rnd.Float64()*1.4-0.2) },
	func(f *fuzzer, x *opCtx) { _ = f.s.SetBorder(f.pick(x.pn), x.dir, f.rnd.Float64()*1.4-0.2) },
	func(f *fuzzer, x *opCtx) { _ = f.s.EvenRow(f.pick(x.pn), Direction(f.rnd.IntN(5))) },
	func(f *fuzzer, x *opCtx) { _ = f.s.ToggleZoom(x.c, f.pick(x.pn)) },
	func(f *fuzzer, x *opCtx) { _ = f.s.NameAgent(f.pick(x.pn), []string{"", "one", "two"}[f.rnd.IntN(3)]) },
	func(f *fuzzer, x *opCtx) { _ = f.s.Attach(x.c, 20+f.rnd.IntN(100), 5+f.rnd.IntN(40)) },
	func(f *fuzzer, x *opCtx) { _ = f.s.Join(x.c, 20+f.rnd.IntN(100), 5+f.rnd.IntN(40)) },
	func(f *fuzzer, x *opCtx) { _ = f.s.Behind(x.c) },
	func(f *fuzzer, x *opCtx) { _ = f.s.Front(x.c) },
	func(f *fuzzer, x *opCtx) { _ = f.s.Detach(x.c) },
	func(f *fuzzer, x *opCtx) { _ = f.s.SetSize(x.c, 1+f.rnd.IntN(120), 1+f.rnd.IntN(40)) },
	func(f *fuzzer, x *opCtx) { _ = f.s.FocusPane(x.c, f.pick(x.pn)) },
	func(f *fuzzer, x *opCtx) { _ = f.s.SelectTab(x.c, f.pick(x.tb)) },
	func(f *fuzzer, x *opCtx) { _ = f.s.SelectSpace(x.c, f.pick(x.sp)) },
	func(f *fuzzer, x *opCtx) { _ = f.s.Touch(x.c) },
	func(f *fuzzer, x *opCtx) { _, _ = f.s.AddGroup(f.pick(x.sp), "g", "", "") },
	func(f *fuzzer, x *opCtx) { _ = f.s.SetTabGroup(f.pick(x.tb), f.pick(x.gr)) },
	func(f *fuzzer, x *opCtx) { _ = f.s.RemoveGroup(f.pick(x.sp), f.pick(x.gr)) },
}

// tabFrom opens a tab from another one and expects who sees it to come back there.
func tabFrom(f *fuzzer, x *opCtx) {
	from := f.pick(x.tb)
	if len(x.pn) >= 14 {
		return
	}
	id, err := f.s.NewTabFrom(from)
	if err != nil {
		return
	}
	if f.s.SelectTab(x.c, id) != nil || f.rnd.IntN(2) == 0 {
		return
	}
	if err := f.s.CloseTab(id); err != nil {
		f.t.Fatal(err)
	}
	if v, _ := f.s.View(x.c); v.Tab != from {
		f.t.Fatalf("%s is at %s, not back at %s", x.c, v.Tab, from)
	}
}

// tabOf opens a tab without a terminal, also in a worktree group, and shows some of them.
func tabOf(f *fuzzer, x *opCtx) {
	shows := Content{Kind: []Kind{KindOverview, KindFiles, KindGit, KindFile, KindDiff}[f.rnd.IntN(5)], Dir: "/work"}
	if shows.Kind == KindFile {
		shows.Path = []string{"a.go", "cmd/a.go"}[f.rnd.IntN(2)]
	}
	group := []ID{"", f.pick(x.gr)}[f.rnd.IntN(2)]
	id, err := f.s.NewTabOf(shows, f.pick(x.sp), []ID{"", f.pick(x.st)}[f.rnd.IntN(2)], "", group)
	if err != nil || f.rnd.IntN(2) == 0 {
		return
	}
	if err := f.s.FocusPane(x.c, id); err != nil {
		return // no such client
	}
	if v, _ := f.s.View(x.c); v.Tab != id || v.Pane != "" {
		f.t.Fatalf("%s is at %+v, not at %s", x.c, v, id)
	}
}

// mirror shows the terminal of a pane in a space, in any stack or beside one, and uses or closes some of them.
func mirror(f *fuzzer, x *opCtx) {
	space, pane, stack := f.pick(x.sp), f.pick(x.pn), []ID{"", f.pick(x.st)}[f.rnd.IntN(2)]
	id, err := f.s.NewTabOf(Content{Kind: KindMirror, Of: pane}, space, stack, "", "")
	if err != nil {
		return
	}
	if _, t, _ := f.s.FindTab(id); f.rnd.IntN(2) == 0 {
		if err := f.s.MoveTabBeside(id, t.Stack, x.dir, f.ratio()); err != nil {
			f.t.Fatal(err)
		}
	}
	if f.rnd.IntN(3) == 0 || f.s.SelectTab(x.c, id) != nil {
		return
	}
	if v, _ := f.s.View(x.c); v.Space != space || v.Tab != id || v.Pane != pane {
		f.t.Fatalf("%s is at %+v, not at %s of %s in %s", x.c, v, id, pane, space)
	}
	f.sizedAt(x.c, pane, id)
	if f.rnd.IntN(2) == 0 {
		if err := f.s.CloseTab(id); err != nil {
			f.t.Fatal(err)
		}
		if _, _, err := f.s.FindPane(pane); err != nil {
			f.t.Fatalf("closing a mirror: %v", err)
		}
	}
}

// touchPane uses a pane where a client has it, which decides its size.
func touchPane(f *fuzzer, x *opCtx) {
	pane := f.pick(x.pn)
	if f.s.TouchPane(x.c, pane) != nil {
		return
	}
	if shown, _ := f.s.ShownTabs(x.c); len(shown) > 0 {
		if _, t, err := f.s.TabFor(x.c, pane); err == nil && slices.Contains(shown, t.ID) {
			f.sizedAt(x.c, pane, t.ID)
		}
	}
}

func (f *fuzzer) sizedAt(c ClientID, pane, tab ID) {
	if _, own, err := f.s.FindPane(pane); err != nil || !f.s.clients[c].behind && f.s.SizeTab(own).ID != tab {
		f.t.Fatalf("%s used %s in %s, but its size is that of %q: %v", c, pane, tab, own.Pane.Place, err)
	}
}

// restart goes on with what is saved, without clients.
func restart(f *fuzzer, _ *opCtx) {
	if f.rnd.IntN(20) > 0 {
		return
	}
	data, err := json.Marshal(Capture(f.s, nil))
	mustOK(f.t, err)
	var saved Saved
	mustOK(f.t, json.Unmarshal(data, &saved))
	mustOK(f.t, saved.Check())
	again, err := json.Marshal(Capture(saved.Session, nil))
	mustOK(f.t, err)
	if string(again) != string(data) {
		f.t.Fatalf("restored %s, want %s", again, data)
	}
	f.s = saved.Session
}

func split(f *fuzzer, x *opCtx) {
	if len(x.pn) < 14 {
		_, _ = f.s.SplitPane(f.pick(x.pn), x.dir, []float64{0, 0, f.rnd.Float64()}[f.rnd.IntN(3)])
	}
}

func (f *fuzzer) ratio() float64 { return []float64{0, 0, f.rnd.Float64()}[f.rnd.IntN(3)] }

func splitStack(f *fuzzer, x *opCtx) {
	if len(x.st) >= 10 {
		return
	}
	id, err := f.s.SplitStack(f.pick(x.st), x.dir, f.ratio(), "", "")
	if err != nil {
		return
	}
	if sp, t, err := f.s.FindTab(id); err != nil || len(sp.StackTabs(t.Stack)) != 1 || slices.Contains(x.st, t.Stack) {
		f.t.Fatalf("split made tab %+v: %v", t, err)
	}
}

func moveToStack(f *fuzzer, x *opCtx) {
	tab, stack, index := f.pick(x.tb), f.pick(x.st), f.rnd.IntN(5)-1
	f.keepsTab(tab, func() error { return f.s.MoveTabTo(tab, stack, index) }, func(sp *Space, t *Tab) bool {
		tabs := sp.StackTabs(stack)
		return slices.Index(tabs, t) == max(0, min(index, len(tabs)-1))
	})
}

func moveBeside(f *fuzzer, x *opCtx) {
	tab, stack := f.pick(x.tb), f.pick(x.st)
	f.keepsTab(tab, func() error { return f.s.MoveTabBeside(tab, stack, x.dir, f.ratio()) }, func(sp *Space, t *Tab) bool {
		return len(sp.StackTabs(t.Stack)) == 1 && !slices.Contains(x.st, t.Stack)
	})
}

// movePane moves a pane and expects the set of panes to stay.
func movePane(f *fuzzer, x *opCtx) {
	m := Move{Side: x.dir, Client: x.c}
	switch f.rnd.IntN(4) {
	case 0:
		m.Tab = f.pick(x.tb)
	case 1:
		m.Space, m.Side = f.pick(x.sp), 0
	case 2:
		m.NewSpace, m.Side = len(x.sp) < 4, 0
	case 3:
		m.Tab, m.Side, m.Ratio, m.Client = f.pick(x.tb), 0, f.ratio(), ""
	}
	pane := f.pick(x.pn)
	err := f.s.MovePane(pane, m)
	_, _, after, _ := f.all()
	slices.Sort(after)
	slices.Sort(x.pn)
	if !slices.Equal(after, x.pn) {
		f.t.Fatalf("move of %s (%v) changed the panes: %v, was %v", pane, err, after, x.pn)
	}
}

func (f *fuzzer) step() {
	x := &opCtx{c: clients[f.rnd.IntN(len(clients))], dir: Direction(1 + f.rnd.IntN(4))}
	x.sp, x.tb, x.pn, x.gr = f.all()
	for _, sp := range f.s.Spaces {
		x.st = append(x.st, sp.stackIDs()...)
	}
	before := map[ClientID]ID{}
	for _, c := range clients {
		if v, err := f.s.View(c); err == nil && c != x.c {
			before[c] = v.Tab
		}
	}
	ops[f.rnd.IntN(len(ops))](f, x)
	// Nobody else is taken from the tab they look at while it exists.
	for c, tab := range before {
		v, err := f.s.View(c)
		if err != nil {
			continue // after a restart
		}
		if v.Tab != tab {
			if _, _, err := f.s.FindTab(tab); err == nil {
				f.t.Fatalf("client %s went from tab %s to %s", c, tab, v.Tab)
			}
		}
	}
}

func (f *fuzzer) moveTab(tab, space ID, index int) {
	f.keepsTab(tab, func() error { return f.s.MoveTab(tab, space, index) },
		func(sp *Space, _ *Tab) bool { return sp.ID == space })
}

// keepsTab moves a tab and expects its ID and its panes' IDs to stay.
func (f *fuzzer) keepsTab(tab ID, move func() error, placed func(*Space, *Tab) bool) {
	_, t, err := f.s.FindTab(tab)
	if err != nil {
		return
	}
	pane := t.Pane.ID
	if move() != nil {
		return
	}
	sp, t, err := f.s.FindTab(tab)
	if err != nil || !placed(sp, t) || t.Pane.ID != pane {
		f.t.Fatalf("move changed tab %s or its panes: %v", tab, err)
	}
}

func (f *fuzzer) record() {
	_, tb, pn, _ := f.all()
	for _, id := range append(tb, pn...) {
		f.ids[id] = true
	}
}

func TestRandomOperations(t *testing.T) {
	for seed := uint64(1); seed <= 20; seed++ {
		f := &fuzzer{t: t, s: New(), rnd: rand.New(rand.NewPCG(seed, 7)), ids: map[ID]bool{}}
		for i := range 400 {
			f.step()
			if err := f.s.Validate(); err != nil {
				t.Fatalf("seed %d step %d: %v", seed, i, err)
			}
			f.record()
			f.checkRecent(seed, i)
			f.checkRows(seed, i)
			f.checkShown(seed, i)
			f.checkContents(seed, i)
			f.checkSizes(seed, i)
		}
		// IDs are never reused, even after objects closed.
		before := len(f.ids)
		f.s.NewSpace("", "")
		f.record()
		if len(f.ids) < before+2 {
			t.Fatalf("seed %d: new objects reused an ID", seed)
		}
		roundTrip(t, f.s)
	}
}

// checkRows requires that a row is either marked as a whole or even.
func (f *fuzzer) checkRows(seed uint64, step int) {
	var check func(*Node)
	check = func(n *Node) {
		if n.leaf() {
			return
		}
		if !n.dragged(n.Axis) && !n.isEven(n.Axis) {
			f.t.Fatalf("seed %d step %d: uneven row that nobody dragged", seed, step)
		}
		for _, a := range n.areas(n.Axis, 1, nil) {
			check(a.node)
		}
	}
	for _, sp := range f.s.Spaces {
		check(sp.Root)
	}
}

// checkShown requires that a client has its tab in sight, and in a space that is
// Alone only that one, in all of the room.
func (f *fuzzer) checkShown(seed uint64, step int) {
	for _, c := range clients {
		v, err := f.s.View(c)
		if err != nil || v.Space == "" {
			continue
		}
		sp, _ := f.s.FindSpace(v.Space)
		tabs, _ := f.s.ShownTabs(c)
		if sp.Alone() && (len(tabs) != 1 || tabs[0] != v.Tab || sp.tab(v.Tab).Cols != sp.Cols || sp.tab(v.Tab).Rows != sp.Rows) {
			f.t.Fatalf("seed %d step %d: %s sees %v at %s alone in %dx%d", seed, step, c, tabs, v.Tab, sp.Cols, sp.Rows)
		}
		if !slices.Contains(tabs, v.Tab) {
			f.t.Fatalf("seed %d step %d: %s has %s out of sight", seed, step, c, v.Tab)
		}
	}
}

// checkContents requires that the contents of a stack are within it and never
// without a cell.
func (f *fuzzer) checkContents(seed uint64, step int) {
	for _, sp := range f.s.Spaces {
		for _, st := range sp.Stacks() {
			if r, in := st.Rect, st.Content; r.H > 0 && (in.Y < r.Y || in.Y+in.H != r.Y+r.H) || in.W < 1 || in.H < 1 {
				f.t.Fatalf("seed %d step %d: contents at %+v of a stack at %+v", seed, step, in, r)
			}
		}
	}
}

// checkSizes requires that a terminal has its size from a place in sight if there is one.
func (f *fuzzer) checkSizes(seed uint64, step int) {
	seen := map[ID]bool{}
	for _, c := range clients {
		if tabs, err := f.s.ShownTabs(c); err == nil && !f.s.clients[c].behind {
			for _, tab := range tabs {
				seen[tab] = true
			}
		}
	}
	for _, sp := range f.s.Spaces {
		for _, t := range sp.Tabs {
			if t.Terminal() == "" || !seen[t.ID] {
				continue
			}
			if _, own, _ := f.s.FindPane(t.Terminal()); !seen[f.s.SizeTab(own).ID] {
				f.t.Fatalf("seed %d step %d: %s is in sight in %s, but has its size from %q", seed, step, own.Pane.ID, t.ID, own.Pane.Place)
			}
		}
	}
}

// checkRecent requires that only tabs that exist are remembered, each once.
func (f *fuzzer) checkRecent(seed uint64, step int) {
	seen := map[ID]bool{}
	for _, id := range f.s.Recent {
		if _, _, err := f.s.FindKey(id); err != nil || seen[id] {
			f.t.Fatalf("seed %d step %d: bad recent tab %s", seed, step, id)
		}
		seen[id] = true
	}
}

// roundTrip saves and restores the session and expects the same objects.
func roundTrip(t *testing.T, s *Session) {
	t.Helper()
	data, err := json.Marshal(s)
	mustOK(t, err)
	var r Session
	mustOK(t, json.Unmarshal(data, &r))
	valid(t, &r)
	again, err := json.Marshal(&r)
	mustOK(t, err)
	if string(again) != string(data) {
		t.Fatal("restored session differs")
	}
}
