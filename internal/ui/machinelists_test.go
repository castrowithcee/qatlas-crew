package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func (f *fleet) agent(target, status string) {
	f.servers[target].Describe(api.Pane{ID: secondPane, Status: api.StatusRunning, Agent: "claude", AgentStatus: status})
	f.settle()
}

func (f *fleet) snapshot(name string) {
	f.t.Helper()
	f.settle()
	f.compare(name)
}

func (f *fleet) rightClick(id string) {
	f.t.Helper()
	x, y := f.find(id)
	f.send(tea.MouseClickMsg{Button: tea.MouseRight, X: x, Y: y}, tea.MouseReleaseMsg{Button: tea.MouseRight, X: x, Y: y})
	f.settle()
}

func (f *fleet) labels() []string {
	c, ok := f.model.pop.(*contextMenu)
	if !ok {
		f.t.Fatal("no menu")
	}
	return c.menu.Labels
}

func (f *fleet) choose(label string) {
	f.t.Helper()
	i := slices.Index(f.labels(), label)
	if i < 0 {
		f.t.Fatalf("no entry %q in %q", label, f.labels())
	}
	f.on("item:" + string(rune('0'+i)))
	f.settle()
}

func (f *fleet) surface(id string) bool {
	_, ok := f.model.targets[id]
	return ok
}

// key is the key of a space or pane on the machine of target.
func (f *fleet) key(target string, id state.ID) string { return string(scopedID(f.id(target), id)) }

// lose takes the connection to target away, for the given reason.
func (f *fleet) lose(target string, err error) {
	f.refuse[target] = err
	f.servers[target].Close()
	f.pass(time.Second)
}

func TestNoHeadingWithoutOtherMachines(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t)
		f.sees("this machine", false)
		if f.surface("host:") {
			t.Error("there is a heading")
		}
	})
}

// threeStates has a machine that needs a login, one that is gone and one that
// is connected.
func threeStates(t *testing.T) *fleet {
	f := newFleet(t, "one", "two", "three")
	f.agent("", api.AgentWorking)
	f.agent("three", api.AgentBlocked)
	f.lose("one", &remote.Error{Target: "one", Kind: remote.ErrAuthRequired})
	f.lose("two", errors.New("no route"))
	return f
}

func TestMachineHeadings(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.sees("this machine", true)
		f.snapshot("machines_one")
		f.send(tea.WindowSizeMsg{Width: 40, Height: 24})
		f.on("switch")
		f.snapshot("machines_one_narrow")
	})
	inBubble(t, func(t *testing.T) {
		f := threeStates(t)
		f.sees("! sign in", true)
		f.sees("○ offline", true)
		f.snapshot("machines_three")
		f.send(keys("ctrl+b")...)
		f.send(keys("esc")...)
		f.send(does(func(m *Model) { m.showList(true) }))
		f.snapshot("machines_three_agents")
		f.send(does(func(m *Model) { m.showList(false) }))
		f.send(tea.WindowSizeMsg{Width: 40, Height: 40})
		f.on("switch")
		f.snapshot("machines_three_narrow")
	})
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one", "two")
		f.lose("one", &remote.Error{Target: "one", Kind: remote.ErrNotInstalled})
		f.lose("two", errors.New("no route"))
		delete(f.refuse, "two")
		f.block["two"] = true
		f.send(does(func(m *Model) { m.reconnectMachine(f.id("two")) }))
		f.settle()
		f.sees("! outdated", true)
		f.sees("○ connecting", true)
	})
}

func TestRowsOfAnotherMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.agent("one", api.AgentWorking)
		f.quiet()
		f.on("space:" + f.key("one", spaceID))
		f.settle()
		if f.model.machine.now.Target != "one" {
			t.Fatal("the machine of the space does not show")
		}
		f.wants("")
		f.goTo("")
		f.send(does(func(m *Model) { m.showList(true) }))
		f.on("agent:" + f.key("one", secondPane))
		f.settle()
		if f.model.machine.now.Target != "one" || f.model.client.Focused() != secondPane {
			t.Errorf("pane %s of %q shows", f.model.client.Focused(), f.model.machine.now.Target)
		}
		f.wants("")
	})
}

// A menu of a row of another machine switches there first, so that what it does
// never reaches the same ids here.
func TestMenuOfARowElsewhere(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.quiet()
		f.rightClick("space:" + f.key("one", spaceID))
		if f.model.machine.now.Target != "one" {
			t.Fatal("it did not switch")
		}
		f.choose("Pin to top")
		f.wants("")
		if got := f.got("one"); !slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, api.MethodSpacePin) }) {
			t.Errorf("got %q", got)
		}
		f.goTo("")
		f.lose("one", errors.New("no route"))
		f.rightClick("space:" + f.key("one", spaceID))
		if f.model.pop != nil || f.model.machine.now.Target != "" {
			t.Error("a machine that is gone has a menu for its space")
		}
		f.on("space:" + f.key("one", spaceID))
		f.settle()
		if f.model.machine.now.Target != "one" {
			t.Error("its last picture does not show")
		}
		f.on("space:" + spaceID)
		f.settle()
		if f.model.machine.now.Target != "" {
			t.Error("there is no way back")
		}
	})
}

func TestMenuOfAMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		host := "host:" + f.id("one")
		f.rightClick("host:")
		if got := f.labels(); !slices.Equal(got, []string{"New space here", "Collapse", "Machines"}) {
			t.Errorf("this machine offers %q", got)
		}
		f.send(keys("esc")...)
		f.rightClick(host)
		if got := f.labels(); !slices.Equal(got, []string{"New space here", "Reconnect", "Rename", "Remove", "Collapse", "Machines"}) {
			t.Errorf("the other offers %q", got)
		}
		f.choose("New space here")
		if f.model.machine.now.Target != "one" || f.model.picker == nil {
			t.Fatalf("%q shows, folder window %t", f.model.machine.now.Target, f.model.picker != nil)
		}
		f.send(keys("esc")...)

		f.lose("one", errors.New("no route"))
		x, y := f.find(host)
		f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
		f.pass(LongPressDelay)
		f.send(longMsg{}, tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
		if got := f.labels(); !slices.Equal(got, []string{"Reconnect", "Rename", "Remove", "Collapse", "Machines"}) {
			t.Errorf("a machine that is gone offers %q", got)
		}
		delete(f.refuse, "one")
		f.choose("Reconnect")
		f.pass(time.Second)
		if f.model.away() {
			t.Error("it did not reconnect")
		}
	})
}

func TestDragStaysOnItsMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		for _, target := range []string{"", "one"} {
			f.servers[target].Change(func(s *state.Session) { s.NewSpace("second "+target, "") })
		}
		f.settle()
		drag := func(from, to string) []string {
			x, y := f.find(from)
			_, end := f.find(to)
			f.quiet()
			f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y},
				tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: end},
				tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: end})
			return f.got("")
		}
		if got := drag("space:"+spaceID, "space:"+f.key("one", spaceID)); len(got) != 0 {
			t.Errorf("dragged over the heading: %q", got)
		}
		f.wants("one")
		x, y := f.find("space:" + f.key("one", spaceID))
		f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y},
			tea.MouseMotionMsg{Button: tea.MouseLeft, X: x, Y: y + 2},
			tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y + 2})
		if got := f.got("one"); len(got) != 1 || !strings.HasPrefix(got[0], api.MethodSpaceMove) {
			t.Errorf("got %q", got)
		}
		f.wants("")
	})
}

func TestSpacesInListOrder(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one", "two")
		f.lose("one", errors.New("no route"))
		f.send(does(stepSpace(1)))
		f.settle()
		if got := f.model.machine.now.Target; got != "two" {
			t.Errorf("%q shows", got)
		}
		f.send(does(func(m *Model) { m.switchSpace(1) }))
		f.settle()
		if got := f.model.machine.now.Target; got != "" {
			t.Errorf("%q shows", got)
		}
		f.send(keys("ctrl+b", "w", "3")...)
		f.settle()
		if got := f.model.machine.now.Target; got != "two" {
			t.Errorf("%q shows", got)
		}
	})
}

func TestGoToAllMachines(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.send(does((*Model).showGoTo))
		f.sees("this machine", true)
		f.sees("on one", true)
		f.send(keys("o", "n", " ", "o", "n", "e")...)
		f.sees("home", false)
		f.send(keys("enter")...)
		f.settle()
		if got := f.model.machine.now.Target; got != "one" {
			t.Errorf("%q shows", got)
		}
	})
}

// Areas, the status line and the narrow button are about the machine of the
// chosen space.
func TestAreasFollowTheChosenSpace(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.servers[""].SetGit(spaceID, api.Git{Branch: "here"})
		f.servers["one"].SetGit(spaceID, api.Git{Branch: "there"})
		f.settle()
		if head, _ := f.model.gitHead(); head != "here" {
			t.Errorf("branch %q", head)
		}
		f.on("space:" + f.key("one", spaceID))
		f.settle()
		if head, _ := f.model.gitHead(); head != "there" {
			t.Errorf("branch %q", head)
		}
		one := f.model.machines()[1]
		if area := f.areas[len(f.areas)-1]; area.client != one.Client || f.model.client.Client != one.Client {
			t.Error("the areas are not on the machine of the space")
		}
		if one.State != machines.Connected {
			t.Error(one.State)
		}
	})
}

func TestLastPictureIsMarkedInTheNarrowView(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.goTo("one")
		f.send(tea.WindowSizeMsg{Width: 40, Height: 24})
		f.lose("one", errors.New("no route"))
		f.sees("last picture", true)
	})
}

func TestSwitcherOfAllMachines(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.send(tea.WindowSizeMsg{Width: 40, Height: 40})
		f.on("switch")
		f.rightClick("sw:host:" + f.id("one"))
		if got := f.labels(); !slices.Contains(got, "Reconnect") {
			t.Errorf("the heading offers %q", got)
		}
		f.send(keys("esc")...)
		f.on("switch")
		f.on("sw:space:" + f.key("one", spaceID))
		f.settle()
		if got := f.model.machine.now.Target; got != "one" {
			t.Errorf("%q shows", got)
		}
	})
}
