package ui

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// groupsOf are arrangements of groups, the first one always at the upper left.
var groupsOf = map[string]func(split func(from int, d state.Direction)){
	"1":       func(func(int, state.Direction)) {},
	"2":       func(split func(int, state.Direction)) { split(0, state.Right) },
	"2_below": func(split func(int, state.Direction)) { split(0, state.Down) },
	"3":       func(split func(int, state.Direction)) { split(0, state.Right); split(1, state.Down) },
	"4": func(split func(int, state.Direction)) {
		split(0, state.Right)
		split(0, state.Down)
		split(1, state.Down)
	},
}

// inGroups is a space whose groups have a tab each, the first one two.
func inGroups(name string) func(*state.Session) {
	return func(s *state.Session) {
		sp, _ := s.FindSpace(s.NewSpace("one", ""))
		stacks := []state.ID{sp.Tabs[0].Stack}
		groupsOf[name](func(from int, d state.Direction) {
			id, _ := s.SplitStack(stacks[from], d, 0, "", "")
			_, t, _ := s.FindTab(id)
			stacks = append(stacks, t.Stack)
		})
		_, _ = s.NewTabIn(stacks[0], "build", "")
	}
}

// startGroups starts in the group at the upper left. Every pane says where it is.
func startGroups(t *testing.T, width, height int, name string) *fixture {
	t.Helper()
	f := start(t, width, height, inGroups(name))
	f.model.areas.list = []Area{
		&testArea{title: "Overview", available: true}, &testArea{title: "Files", available: true},
		&testArea{title: "Git", available: true},
	}
	f.write()
	f.server.Requests()
	return f
}

func (f *fixture) write() {
	f.t.Helper()
	f.settle()
	for _, tile := range f.model.tiles(f.model.layout()) {
		f.show(tile.id, cursorAt(2, 1), "pane "+string(tile.id), "$", strings.Repeat("0123456789", 20)[:tile.inner.Width-1])
	}
}

func (f *fixture) stacks() (ids []state.ID) {
	for _, st := range f.model.space().Stacks() {
		ids = append(ids, st.ID)
	}
	return ids
}

func TestGroupsOnTheScreen(t *testing.T) {
	for name := range groupsOf {
		for _, width := range []int{80, 120, 200} {
			t.Run(fmt.Sprintf("%s in %d", name, width), func(t *testing.T) {
				f := startGroups(t, width, 14, name)
				f.snapshot(fmt.Sprintf("groups_%s_%d", name, width))
				for _, id := range f.stacks() { // what always stays in reach
					f.mustHave(true, "new:"+string(id), "splitpane:"+string(id), "tab:"+string(f.client.ActiveTab(id)))
				}
				f.mustHave(true, "area:1", "area:2", "actions")
				if width > 80 {
					f.mustHave(true, "area:3", "full")
				}
			})
		}
	}
	t.Run("narrow", func(t *testing.T) {
		side := &Sidebar{Narrow: func() int { return 64 }}
		f := startSide(t, 40, 14, side, inGroups("4"))
		if room := PaneRoom(40, 14, side); !room.OneTab || !f.model.room.OneTab {
			t.Errorf("told %+v, then %+v", room, f.model.room)
		}
		f.write()
		f.snapshot("groups_narrow")
		f.send(tea.WindowSizeMsg{Width: 120, Height: 14})
		f.settle()
		if got := len(f.model.tiles(f.model.layout())); got != 4 || f.model.room.OneTab {
			t.Errorf("%d panes in the wide view, told %+v", got, f.model.room)
		}
	})
}

// The button splits its own group, also one that is not active, and the new terminal has the focus.
func TestSplitAnyGroup(t *testing.T) {
	for label, to := range map[string]string{
		"Split right": api.Right, "Split left": api.Left, "Split up": api.Up, "Split down": api.Down,
	} {
		t.Run(label, func(t *testing.T) {
			f := startGroups(t, 200, 30, "2")
			before := f.stacks()
			id := before[1]
			f.tapped("splitpane:" + string(id))
			f.wantEntries("Split right", "Split left", "Split up", "Split down")
			f.pick(label)
			f.want(fmt.Sprintf(`stack.focus {"id":%q}`, id), fmt.Sprintf(`stack.split {"stack":%q,"direction":%q,"focus":true}`, id, to))
			now := f.stacks()
			at := slices.Index(now, f.client.Stack())
			want := 2
			if to == api.Left || to == api.Up {
				want = 1
			}
			if len(now) != 3 || at != want || slices.Contains(before, now[at]) {
				t.Errorf("%s of %v is active, before %v", now[at], now, before)
			}
			if got := len(f.model.tiles(f.model.layout())); got != 3 {
				t.Errorf("%d panes show", got)
			}
		})
	}
}

func TestClickMakesAGroupActive(t *testing.T) {
	f := startGroups(t, 200, 30, "4")
	ids := f.stacks()
	f.on("pane:" + string(f.tabPane(ids[2])))
	f.want(fmt.Sprintf(`pane.focus {"id":%q}`, f.tabPane(ids[2])))
	for _, i := range []int{1, 3} { // the free part of a row
		g := f.model.layout().group(ids[i])
		x, y := f.find("splitpane:" + string(ids[i]))
		if f.tap(x+10, y); y != g.row.Y {
			t.Fatalf("group %d has its row at %d, not %d", i, y, g.row.Y)
		}
		f.want(fmt.Sprintf(`stack.focus {"id":%q}`, ids[i]))
	}

	tabs := f.model.space().StackTabs(ids[0])
	if len(tabs) != 2 {
		t.Fatal("the first group needs two tabs")
	}
	f.on("tab:" + string(tabs[1].ID))
	f.want(fmt.Sprintf(`stack.focus {"id":%q}`, ids[0]), fmt.Sprintf(`tab.select {"id":%q}`, tabs[1].ID))
	f.tapped("new:" + string(ids[3]))
	f.press("enter")
	f.want(fmt.Sprintf(`stack.focus {"id":%q}`, ids[3]),
		fmt.Sprintf(`tab.create {"space":%q,"focus":true,"stack":%q}`, f.model.space().ID, ids[3]))
	if got := len(f.model.space().StackTabs(ids[3])); got != 2 {
		t.Errorf("%d tabs in the group of the button", got)
	}
}

// The toolbar is above the group at the upper right and is about the active one.
func TestToolbarIsAboutTheActiveGroup(t *testing.T) {
	f := startGroups(t, 200, 30, "4")
	ids := f.stacks()
	x, y := f.find("area:2")
	if g := f.model.layout().group(ids[2]); !g.row.contains(x, y) || !g.last || g.active {
		t.Fatalf("Files is at %d,%d, the row at %+v", x, y, g.row)
	}
	for range 2 {
		f.on("area:2")
		f.want()
		if f.client.Stack() != ids[0] {
			t.Fatalf("%s is active", f.client.Stack())
		}
	}
	if f.model.shownArea() != nil {
		t.Error("the second click leaves the area open")
	}

	// An area over all groups leaves the rows at the top, and a tab there leads back.
	f.on("area:2")
	f.snapshot("groups_area")
	f.mustHave(true, "row:"+string(ids[0]), "row:"+string(ids[2]))
	f.mustHave(false, "row:"+string(ids[1]), "row:"+string(ids[3]))
	f.on("tab:" + string(f.client.ActiveTab(ids[2])))
	f.want(fmt.Sprintf(`stack.focus {"id":%q}`, ids[2]))
	if f.model.shownArea() != nil {
		t.Error("the area still covers the tab")
	}
	f.on("area:2")
	f.on("beside")
	f.settle()
	f.write()
	f.snapshot("groups_area_beside")
}

func TestDragLinesBetweenGroups(t *testing.T) {
	f := startGroups(t, 200, 30, "4")
	ids := f.stacks()
	widths := func() (out []int) {
		f.settle()
		for _, st := range f.model.space().Stacks() {
			out = append(out, st.Rect.W, st.Rect.H)
		}
		return out
	}
	even := widths()
	drag := func(id string, dx, dy int) {
		t.Helper()
		x, y := f.find(id)
		if s, _ := f.model.router.at(x, y); s.ID != id { // the free part of a row
			at := f.model.layout().group(ids[3]).row
			x = at.X + at.Width - 1
		}
		f.drag(x, y, [2]int{x + dx, y + dy})
	}
	drag("line:"+string(ids[0]), -20, 0)
	if got := widths(); got[0] != even[0]-20 || got[4] != even[4]+20 {
		t.Errorf("side by side %v, before %v", got, even)
	}
	if got := f.server.Requests(); len(got) == 0 || got[0].Method != api.MethodStackResize {
		t.Errorf("asked for %v", got)
	}
	for range 2 {
		f.on("line:" + string(ids[0]))
	}
	f.want(fmt.Sprintf(`stack.even {"stack":%q,"side":"right"}`, ids[0]))
	if got := widths(); !slices.Equal(got, even) {
		t.Errorf("evened out %v, before %v", got, even)
	}

	drag("row:"+string(ids[3]), 0, 4)
	if got := widths(); got[5] != even[5]+4 || got[7] != even[7]-4 || got[1] != even[1] {
		t.Errorf("one above the other %v, before %v", got, even)
	}
	at := f.model.layout().group(ids[3]).row
	f.server.Requests()
	for range 2 {
		f.tap(at.X+at.Width-1, at.Y)
	}
	f.want(fmt.Sprintf(`stack.even {"stack":%q,"side":"down"}`, ids[2]))
	if got := widths(); !slices.Equal(got, even) {
		t.Errorf("evened out %v, before %v", got, even)
	}
}

// Each row overflows, scrolls and moves its tabs on its own.
func TestRowsOverflowOnTheirOwn(t *testing.T) {
	f := start(t, 120, 20, func(s *state.Session) {
		inGroups("2")(s)
		sp := s.Spaces[0]
		stacks := sp.Stacks()
		for i := range 24 { // the tabs of both groups take turns
			_, _ = s.NewTabIn(stacks[i%2].ID, "", "")
		}
	})
	ids := f.stacks()
	tabs := [2][]*state.Tab{f.model.space().StackTabs(ids[0]), f.model.space().StackTabs(ids[1])}
	shows := func(tab *state.Tab) bool {
		return slices.ContainsFunc(f.model.router.surfaces, func(s Surface) bool { return s.ID == "tab:"+string(tab.ID) })
	}
	f.snapshot("groups_overflow")
	for range 3 {
		f.on("next:" + string(ids[1]))
	}
	f.want(fmt.Sprintf(`stack.focus {"id":%q}`, ids[1]))
	if shows(tabs[1][0]) || !shows(tabs[1][3]) || !shows(tabs[0][0]) {
		t.Error("the arrow of one row did not move that alone")
	}
	f.tapped("next:" + string(ids[0]))
	f.tapped("prev:" + string(ids[1]))
	f.server.Requests()
	if shows(tabs[0][0]) || !shows(tabs[0][1]) || shows(tabs[1][1]) || !shows(tabs[1][2]) {
		t.Error("the rows moved together")
	}

	// A tab goes before another one of its own row, wherever those of the other group are.
	f.tapped("prev:" + string(ids[0]))
	f.server.Requests()
	from, y := f.find("tab:" + string(tabs[0][1].ID))
	to, _ := f.find("tab:" + string(tabs[0][0].ID))
	f.drag(from+1, y, [2]int{to, y})
	all := f.model.space().Tabs
	f.settle()
	if got := f.model.space().StackTabs(ids[0]); got[0].ID != tabs[0][1].ID || got[1].ID != tabs[0][0].ID || len(got) != len(tabs[0]) {
		t.Errorf("the first tabs are %s and %s", got[0].ID, got[1].ID)
	}
	if len(f.model.space().Tabs) != len(all) || len(f.model.space().StackTabs(ids[1])) != len(tabs[1]) {
		t.Error("the other group changed")
	}
	x, _ := f.find("new:" + string(ids[1]))
	f.server.Requests()
	f.drag(from+1, y, [2]int{x, y})
	// into the other group, at its end
	f.want(fmt.Sprintf(`stack.move_tab {"tab":%q,"stack":%q,"index":%d}`, tabs[0][0].ID, ids[1], len(tabs[1])))
}

// What is about the active pane shows in its group, and leaves the others as they are.
func TestActiveGroupHoldsItsOwn(t *testing.T) {
	f := startGroups(t, 200, 50, "4")
	ids := f.stacks()
	f.on("row:" + string(ids[3]))
	f.on("pane:" + string(f.tabPane(ids[3])))
	f.settle()
	id := f.client.Focused()
	at := f.model.layout().group(ids[3])
	inside := func(what string, r Rect) {
		t.Helper()
		if r.Width == 0 || !at.at.contains(r.X, r.Y) || !at.at.contains(r.X+r.Width-1, r.Y+r.Height-1) {
			t.Errorf("%s at %+v is not within %+v", what, r, at.at)
		}
	}
	f.model.View()
	if c := f.model.host.now; c == nil || !at.at.contains(c.x, c.y) {
		t.Errorf("cursor at %+v", c)
	}
	f.model.do("copy_mode")
	f.settle()
	l := f.model.layout()
	badge, _ := f.model.modeBox(l.here())
	inside("the badge of copy mode", badge)
	f.model.leaveMode()

	f.describe(id)
	f.writeRows(id, 0)
	other := f.tile(f.tabPane(ids[1]))
	f.opensAs(config.PromptBelow)
	f.press("ctrl+e")
	f.settle()
	box := func() Rect {
		t.Helper()
		p := f.model.promptPlaces()
		if len(p) != 1 {
			t.Fatalf("%d prompts on the screen", len(p))
		}
		return p[0].box
	}
	inside("the prompt", box())
	if got := f.tile(id); got.inner.Height >= at.at.Height || got.skip == 0 {
		t.Errorf("the pane above the prompt has %d of %d rows, %d skipped", got.inner.Height, at.at.Height, got.skip)
	}
	if got := f.tile(other.id); got.inner != other.inner || got.skip != 0 {
		t.Errorf("another group changed to %+v", got.inner)
	}
	f.snapshot("groups_prompt")
	f.moveWindow(config.PromptBeside)
	inside("the prompt beside", box())
	if got := f.tile(id).inner; got.X+got.Width > box().X || got.Height != at.at.Height {
		t.Errorf("pane %+v beside the prompt %+v", got, box())
	}
}

// tabPane is the pane of the active tab of a group.
func (f *fixture) tabPane(stack state.ID) state.ID {
	_, tab := f.model.tab(f.client.ActiveTab(stack))
	return tab.Pane.ID
}

func TestRenameAndWheelInTheRowOfAGroup(t *testing.T) {
	f := startGroups(t, 200, 30, "4")
	ids := f.stacks()
	id := f.client.ActiveTab(ids[3])
	f.on("tab:" + string(id))
	f.on("tab:" + string(id))
	f.settle()
	f.server.Requests()
	g := f.model.layout().group(ids[3])
	if c := f.model.View().Cursor; c == nil || !g.row.contains(c.X, c.Y) {
		t.Fatalf("the cursor of the name is at %+v, the row at %+v", c, g.row)
	}
	f.press("x", "enter")
	f.want(named(id, "4x"))

	// The wheel stays among the tabs of the group it is over.
	first := f.model.space().StackTabs(ids[0])
	x, y := f.find("tab:" + string(first[0].ID))
	for i := range 3 {
		f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: x, Y: y})
		f.want(fmt.Sprintf(`tab.select {"id":%q}`, first[(i+1)%2].ID))
	}
}

func TestImagesOfEveryGroup(t *testing.T) {
	f := startImages(t, tea.ImageProtocolKitty, inGroups("2"))
	f.write()
	panes := f.model.tiles(f.model.layout())
	for _, p := range panes {
		f.place(p.id, placed(1, 2, 3))
	}
	got := f.shown()
	for _, p := range panes {
		if !got[image.Pt(p.inner.X+2, p.inner.Y+3)] {
			t.Errorf("no image in %s", p.id)
		}
	}
}
