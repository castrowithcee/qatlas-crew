package ui

import (
	"errors"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// diffArea stands for a view with diffs and for the tab for them.
type diffArea struct {
	testArea
	host  Host
	apart []bool
	has   string // what the tab was given last
}

func (a *diffArea) Attach(h Host)     { a.host = h }
func (a *diffArea) ShowDiff(what any) { a.has = what.(string) }
func (a *diffArea) Title() string     { return a.has }

func (a *diffArea) Update(msg tea.Msg) (tea.Cmd, bool) {
	if apart, ok := msg.(DiffsApart); ok {
		a.apart = append(a.apart, bool(apart))
	}
	return a.testArea.Update(msg)
}

// diffRig opens git in the second sidebar and the tabs for its diffs.
type diffRig struct {
	*fixture
	views, tabs []*diffArea
}

// make is an AreaMaker.
func (r *diffRig) make(_ *client.Client, t *state.Tab) Area {
	a := &diffArea{testArea: testArea{title: kindTitle(t.Kind)}}
	if t.Kind == state.KindDiff {
		r.tabs = append(r.tabs, a)
	} else {
		r.views = append(r.views, a)
	}
	return a
}

func withDiffs(f *fixture) *diffRig {
	f.t.Helper()
	r := &diffRig{fixture: f}
	for _, sp := range f.client.Spaces() {
		f.server.SetFolder(sp.ID, api.GitFolder{Repos: 1})
	}
	f.model.areas.make = r.make
	f.settle()
	return r
}

// git is the view with the keyboard.
func (r *diffRig) git() *diffArea {
	r.t.Helper()
	r.opens(state.KindGit)
	return r.model.activeArea().Area.(*diffArea)
}

func (r *diffRig) shows(view *diffArea, what string) {
	r.t.Helper()
	r.model.client.Ordered(func() { view.host.ShowDiff(what, true) })
	r.settle()
	if r.shownKind() != state.KindGit {
		r.t.Fatalf("%q has the keyboard", r.shownKind())
	}
	if _, tab := r.client.Tab(); tab.Kind != state.KindDiff || r.model.areaByID(tab.ID).Area.(*diffArea).has != what {
		r.t.Fatalf("the active tab shows %+v", tab)
	}
}

func (r *diffRig) count(want int) {
	r.t.Helper()
	n := 0
	for _, sp := range r.client.Spaces() {
		for _, t := range sp.Tabs {
			if t.Kind == state.KindDiff {
				n++
			}
		}
	}
	if n != want {
		r.t.Errorf("%d tabs for diffs, want %d", n, want)
	}
}

// Each folder has a tab of its own, which only the view for that folder fills.
func TestEachFolderHasItsTabForDiffs(t *testing.T) {
	r := withDiffs(start(t, 160, 20, grouped))
	sp := r.model.space()
	home, login := sp.Tabs[0], sp.Tabs[1]
	first := r.git()
	r.shows(first, "a.go")
	_, own := r.client.Tab()
	r.model.selectTab(login.ID)
	r.settle()
	second := r.git()
	if second == first {
		t.Fatal("the worktree has the view of the space")
	}
	r.shows(second, "a.go")
	_, tree := r.client.Tab()
	if tree.Group != login.Group || r.model.tabName(r.client, r.model.space(), tree) != "a.go · login" ||
		r.model.tabName(r.client, r.model.space(), own) != "a.go" {
		t.Errorf("tabs %+v and %+v", own, tree)
	}
	first.host.ShowDiff("b.go", true) // of a view out of sight, as for an answer that comes late
	r.settle()
	if r.tabs[1].has != "a.go" {
		t.Errorf("the worktree shows %q", r.tabs[1].has)
	}
	r.model.openSpace(r.model.machine.now.ID, r.space("docs").ID)
	r.settle()
	r.shows(r.git(), "c.go")
	r.count(3)
	if len(r.tabs) != 3 || r.tabs[1].has != "a.go" || r.tabs[2].has != "c.go" {
		t.Errorf("%d tabs", len(r.tabs))
	}
	r.model.selectTab(home.ID)
	r.settle()
	r.shows(r.git(), "d.go")
	r.count(3)
}

func TestTabForDiffsOfAMirror(t *testing.T) {
	b := newBeside(t)
	r := withDiffs(b.fixture)
	b.openMirror()
	b.stand(api.PaneGit{Git: &api.Git{Branch: "topic", Files: 3}})
	view := r.git()
	for _, what := range []string{"a.go", "b.go", "c.go"} {
		r.shows(view, what)
	}
	_, tab := r.client.Tab()
	if tab.Dir != "/there" || !tab.Away || r.git() != view {
		t.Errorf("tab %+v", tab)
	}
	r.count(1)
	r.model.selectTab(b.own.ID)
	r.settle()
	r.shows(r.git(), "a.go")
	r.count(2)
}

// Diffs go to the tab only where the view stands beside the tabs.
func TestWhereDiffsHaveATab(t *testing.T) {
	r := withDiffs(startNarrow(t, 160, 20, onePane))
	view := r.git()
	size := func(width int) { r.send(tea.WindowSizeMsg{Width: width, Height: 20}); r.settle() }
	r.model.toggleFullWidth()
	r.model.toggleFullWidth()
	size(80) // no room for both
	size(160)
	size(44)
	size(160)
	if want := []bool{true, false, true, false, true, false, true}; !slices.Equal(view.apart, want) {
		t.Errorf("was told %v, want %v", view.apart, want)
	}
	r.opensTab(state.KindGit)
	if tab := r.views[len(r.views)-1]; tab == view || len(tab.apart) != 0 {
		t.Errorf("git in a tab was told %v", tab.apart)
	}
	r.git()
	r.model.toggleFullWidth()
	r.model.client.Ordered(func() { view.host.ShowDiff("a.go", true) })
	r.settle()
	r.count(0)
}

func TestOlderServerHasNoTabForDiffs(t *testing.T) {
	r := withDiffs(startSide(t, 160, 20, &Sidebar{Narrow: func() int { return 0 }}, onePane, proto.CapTabDiffs))
	view := r.git()
	r.model.client.Ordered(func() { view.host.ShowDiff("a.go", true) })
	r.settle()
	r.count(0)
	if len(view.apart) != 0 || r.model.pop != nil {
		t.Errorf("was told %v", view.apart)
	}
}

// Another tab under the keyboard of the view takes it, also right after a diff.
func TestTheKeyboardLeavesTheViewForATab(t *testing.T) {
	r := withDiffs(start(t, 160, 20, onePane))
	pane := r.client.Focused()
	view := r.git()
	r.model.client.Ordered(func() { view.host.ShowDiff("a.go", true) })
	r.typeText("x") // typed before the tab is there
	r.settle()
	r.took(&view.testArea, "shown", "key x")
	_, tab := r.client.Tab()
	r.on("tab:" + string(tab.ID))
	r.settle()
	if r.shownKind() != state.KindDiff {
		t.Errorf("%q has the keyboard after a click on the tab", r.shownKind())
	}
	r.shows(r.git(), "b.go")
	r.press("esc")
	if r.shownKind() != state.KindDiff {
		t.Errorf("%q has the keyboard after escape", r.shownKind())
	}
	r.shows(r.git(), "b.go")
	r.model.focusPane(pane)
	r.settle()
	if r.shownKind() != state.KindTerminal {
		t.Errorf("%q has the keyboard", r.shownKind())
	}
}

// This version of the interface meets a tab of a kind it does not know as an older one meets one for diffs.
func TestAnInterfaceWithoutDiffs(t *testing.T) {
	f, _, _ := withAreas(t, 160, 20)
	f.opensTab(state.KindDiff)
	f.shows(true, "This tab shows diff, which needs a newer version of qcrew here.", "How to update", "± Diff")
	f.press("x", "enter")
	_, tab := f.client.Tab()
	f.closes(tab.ID)
	if f.shownKind() != state.KindTerminal {
		t.Errorf("shows %q", f.shownKind())
	}
}

// Every id is there on both machines.
func TestDiffsStayOnTheirMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "devbox")
		f.send(tea.WindowSizeMsg{Width: 160, Height: 24})
		f.settle()
		r := &diffRig{}
		f.model.areas.make = r.make
		choose := func(what string) {
			t.Helper()
			f.model.openArea(state.KindGit)
			f.settle()
			f.model.activeArea().Area.(*diffArea).host.ShowDiff(what, true)
			f.settle()
			if f.model.viewWithKeys() != state.KindGit {
				t.Error("the view lost the keyboard")
			}
		}
		shown := func() string {
			_, tab := f.model.client.Tab()
			if tab.Kind != state.KindDiff {
				return "no diff"
			}
			return f.model.areaByID(tab.ID).Area.(*diffArea).has
		}
		choose("here.go")
		here := f.model.activeArea().Area.(*diffArea)
		f.goTo("devbox")
		here.host.ShowDiff("late.go", true) // an answer from before
		f.settle()
		if got := shown(); got != "no diff" {
			t.Errorf("the other machine shows %q", got)
		}
		choose("there.go")
		f.goTo("")
		if got := shown(); got != "here.go" { // it is still chosen in the view
			t.Errorf("back it shows %q", got)
		}

		// A connection that ends while the tab is on its way leaves the keyboard usable.
		f.goTo("devbox")
		f.refuse["devbox"] = errors.New("no route")
		f.model.openArea(state.KindGit)
		f.model.activeArea().Area.(*diffArea).host.ShowDiff("lost.go", true)
		f.servers["devbox"].Close()
		f.settle()
		delete(f.refuse, "devbox")
		f.pass(3 * time.Second)
		if f.model.away() || f.model.dock.follows {
			t.Error("the view waits for its tab for ever")
		}
	})
}
