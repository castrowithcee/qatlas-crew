package machines

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

func TestWithoutSavedMachines(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t).begin()
		own := r.want("", Connected).Client
		r.pass(time.Hour)
		if len(r.Machines()) != 1 || r.Selected().ID != Own || r.Selected().Client != own || r.Trouble() != nil {
			t.Errorf("got %v", r.Machines())
		}
		r.front("")
		if n, asked := r.hosts[""].attempts(), r.hosts[""].now().Requests(); n != 0 || len(asked) != 0 {
			t.Errorf("%d attempts, and the server was asked for %v", n, asked)
		}
		if exists(r.layout.Root) {
			t.Error("something was written")
		}
	})
}

func TestAllMachinesAreCurrent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, "one", "two").begin()
		r.front("")
		for _, target := range []string{"one", "two"} {
			s, m := r.hosts[target].now(), r.want(target, Connected)
			if got := spaces(m); !slices.Equal(got, []string{"on " + target}) {
				t.Errorf("%s has %v", target, got)
			}
			s.Change(func(st *state.Session) { st.NewSpace("more of "+target, "") })
			s.SetAgents(m.Client.Spaces()[0].ID, api.AgentBlocked)
			pane := m.Client.Spaces()[0].Tabs[0].PaneIDs()[0]
			s.Describe(api.Pane{ID: pane, Status: api.StatusRunning, AgentStatus: api.AgentBlocked})
			r.settle()
			if got := spaces(m); !slices.Equal(got, []string{"on " + target, "more of " + target}) {
				t.Errorf("%s has %v", target, got)
			}
			if m.Client.AgentStatus(m.Client.Spaces()[0].ID) != api.AgentBlocked {
				t.Errorf("%s: the agent is missing", target)
			}
		}
		if own := r.want("", Connected).Client; len(own.Spaces()) != 1 || own.AgentStatus(own.Spaces()[0].ID) != "" {
			t.Error("another machine changed this one")
		}
	})
}

func TestEveryMachineNamesItsSystem(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, "one", "two", "old")
		r.hosts["one"].os, r.hosts["two"].os = "windows", "darwin"
		r.begin()
		for target, want := range map[string]string{"one": "windows", "two": "darwin", "old": ""} {
			r.choose(target)
			if got := r.Selected().Client.ServerOS(); got != want {
				t.Errorf("%s runs %q, want %q", target, got, want)
			}
		}
	})
}

func TestSelect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, "one", "two").begin()
		if err := r.Select("nonsense"); !errors.Is(err, remote.ErrUnknownMachine) {
			t.Error(err)
		}
		r.Resize(api.Size{Cols: 100, Rows: 30})
		for _, target := range []string{"one", "two", "", "one"} {
			r.choose(target)
			r.front(target)
			s, m := r.hosts[target].now(), r.Selected()
			s.Show(m.Client.Focused(), clienttest.Screen(9, 1, "it is "+target))
			r.settle()
			if m.Client.Screen(m.Client.Focused()) == nil {
				t.Errorf("%q shows nothing", target)
			}
		}
		if got := r.hosts["two"].now().Requests(); len(got) != 3 || got[0].Method != api.MethodClientResize ||
			!strings.Contains(got[0].Params, `"cols":100`) {
			t.Errorf("the other machine was asked for %v", got)
		}
		if n := r.hosts["one"].attempts() + r.hosts["two"].attempts() + r.hosts[""].attempts(); n != 2 {
			t.Errorf("%d attempts for three machines, one of which was there", n)
		}
	})
}

func TestTheSelectedMachineIsRemembered(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, "one", "two").begin()
		r.choose("two")
		id := r.Selected().ID
		r.Close()
		if again := r.begin(); again.Selected().ID != id {
			t.Errorf("then %v", again.Selected())
		}
		r.front("two")
		r.Close()
		if _, err := remote.SetEnabled(r.layout, id, false); err != nil {
			t.Fatal(err)
		}
		if again := r.begin(); again.Selected().ID != Own {
			t.Errorf("without it %v", again.Selected())
		}
		r.front("")
		// It was not the user who chose this machine.
		if saved, err := r.layout.SelectedMachine(); saved != id || err != nil {
			t.Errorf("remembered %q, %v", saved, err)
		}
	})
}

func TestTypingAfterSelectWaitsForTheMachine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, "one").begin()
		own, one := r.want("", Connected).Client, r.want("one", Connected).Client
		var typed []string
		own.Act(api.MethodSpaceSelect, api.Target{ID: own.Spaces()[0].ID})
		own.Ordered(func() { typed = append(typed, "own") })
		if err := r.Select(r.at("one").ID); err != nil {
			t.Fatal(err)
		}
		one.Ordered(func() { typed = append(typed, "one at "+string(one.Focused())) })
		r.settle()
		if !slices.Equal(typed, []string{"one at " + string(one.Focused())}) || one.Focused() == "" {
			t.Errorf("typed %q", typed)
		}
	})
}

func TestAnEmptySessionGetsASpaceWhenItIsSelected(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, "one")
		r.hosts["one"].empty = true
		r.begin()
		if got := spaces(r.want("one", Connected)); len(got) != 0 {
			t.Fatalf("a machine in the background got %v", got)
		}
		r.choose("one")
		if got := spaces(r.Selected()); len(got) != 1 || r.Selected().Client.Focused() == "" {
			t.Errorf("then it has %v", got)
		}
	})
}

func TestAServerWithoutBackground(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, "one")
		for _, h := range r.hosts {
			h.lacks = []string{proto.CapBackground}
		}
		r.begin()
		if m := r.want("one", Outdated); m.Reason != client.ErrNoBackground.Error() {
			t.Errorf("because of %q", m.Reason)
		}
		for range 2 {
			r.choose("one")
			r.want("one", Connected)
			r.want("", Outdated)
			r.choose("")
			r.want("", Connected)
			r.want("one", Outdated)
		}
	})
}

func TestSelectWhileConnecting(t *testing.T) {
	for name, lacks := range map[string][]string{"new server": nil, "old server": {proto.CapBackground}} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := newRig(t, "one")
				r.hosts["one"].slow, r.hosts["one"].lacks = 3*time.Second, lacks
				r.begin()
				r.choose("one")
				r.front("one")
				r.want("one", Connecting)
				r.pass(10 * time.Second)
				r.want("one", Connected)
				r.front("one")

				r.choose("")
				r.hosts["one"].now().Close()
				r.settle()
				r.choose("one")
				r.pass(time.Second)
				r.choose("")
				r.pass(10 * time.Second)
				if r.front(""); lacks == nil {
					r.want("one", Connected)
				} else {
					r.want("one", Outdated)
				}
			})
		})
	}
}

// The changes and what they leave alone follow herdr (src/client/catalog_reload.rs,
// src/client/endpoint/supervisor.rs, live_catalog_*).
func TestTheDirectoryChanges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t).begin()
		r.hosts["one"], r.hosts["two"] = &host{}, &host{}
		r.change(remote.Add(r.layout, "one", "one", ""))
		one := r.want("one", Connected)
		r.change(remote.Add(r.layout, "two", "two", ""))
		two := r.want("two", Connected)

		r.change(remote.Rename(r.layout, two.ID, "renamed"))
		if m := r.want("two", Connected); m.Name != "renamed" || m.Client != two.Client {
			t.Errorf("renamed it is %v", m)
		}
		r.change(remote.SetEnabled(r.layout, two.ID, false))
		if len(r.Machines()) != 2 {
			t.Errorf("a disabled machine is listed in %v", r.Machines())
		}
		r.change(remote.SetEnabled(r.layout, two.ID, true))
		if m := r.want("two", Connected); m.Client == two.Client {
			t.Error("a machine that was disabled kept its connection")
		}
		if m := r.want("one", Connected); m.Client != one.Client {
			t.Error("the changes reached another machine")
		}
	})
}

func (r *rig) retarget(target, to string) {
	r.t.Helper()
	all, err := remote.Machines(r.layout)
	if err != nil {
		r.t.Fatal(err)
	}
	for i := range all {
		if all[i].Target == target {
			all[i].Target = to
		}
	}
	r.hosts[to] = &host{}
	file := filepath.Join(r.layout.State(), "machines.json")
	r.change(remote.Machine{}, store.WriteState(file, 1, map[string]any{"machines": all}))
}

func TestTheDirectoryChangesTheSelectedMachine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, "one").begin()
		r.choose("one")
		before := r.Selected()

		r.change(remote.Rename(r.layout, before.ID, "renamed"))
		if m := r.Selected(); m.Name != "renamed" || m.Client != before.Client {
			t.Errorf("renamed it is %v", m)
		}
		r.retarget("one", "elsewhere")
		if m := r.Selected(); m.ID != before.ID || !slices.Equal(spaces(m), []string{"on elsewhere"}) {
			t.Errorf("at another address it is %v", m)
		}
		r.front("elsewhere")
		r.change(remote.Remove(r.layout, before.ID))
		if len(r.Machines()) != 1 || r.Selected().ID != Own {
			t.Errorf("removed it leaves %v", r.Machines())
		}
		r.front("")
	})
}

func TestABrokenDirectoryChangesNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, "one").begin()
		file := filepath.Join(r.layout.State(), "machines.json")
		if err := store.WriteState(file, 1, map[string]any{"machines": []int{1}}); err != nil {
			t.Fatal(err)
		}
		r.pass(time.Minute)
		if r.Trouble() == nil || len(r.Machines()) != 2 {
			t.Errorf("got %v with %v", r.Trouble(), r.Machines())
		}
		r.removeAll(file)
		if r.Trouble() != nil || len(r.Machines()) != 1 {
			t.Errorf("mended it is %v with %v", r.Trouble(), r.Machines())
		}
	})
}

func (r *rig) removeAll(file string) {
	r.change(remote.Machine{}, store.WriteState(file, 1, map[string]any{"machines": []remote.Machine{}}))
}

func TestRemovedWhileItIsUsed(t *testing.T) {
	for name, hangs := range map[string]bool{"works": false, "hangs": true} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := newRig(t, "one").begin()
				r.choose("one")
				used := r.Selected()
				if hangs {
					r.hosts["one"].now().Hang()
				}
				typeIn(used, "x")
				if _, err := remote.Remove(r.layout, used.ID); err != nil {
					t.Fatal(err)
				}
				r.pass(lookInterval)
				if r.Selected().ID != Own {
					t.Errorf("then %v is selected", r.Selected())
				}
				typeIn(used, "nobody gets this")
				if len(used.Client.Spaces()) != 1 {
					t.Error("what was known of it is gone")
				}
				start := time.Now()
				typeIn(r.Selected(), "y")
				r.settle()
				if got := typed(r.hosts[""]); len(got) != 1 || time.Since(start) != 0 {
					t.Errorf("this machine got %v after %v", got, time.Since(start))
				}
				if got := typed(r.hosts["one"]); !hangs && len(got) != 1 {
					t.Errorf("the removed one got %v", got)
				}
			})
		})
	}
}

func TestCloseDuringEverything(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, "hangs", "refuses", "does not answer")
		r.hosts["refuses"].refuse = errors.New("no")
		r.hosts["does not answer"].hangs = true
		r.begin()
		r.hosts["hangs"].now().Hang()
		r.pass(time.Second)
		start := time.Now()
		r.Close()
		if took := time.Since(start); took > 5*time.Second {
			t.Errorf("took %v", took)
		}
		synctest.Wait()
		r.Sync()
	})
}

func TestExtraConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, "one").begin()
		if _, err := r.Extra("nobody"); !errors.Is(err, remote.ErrUnknownMachine) {
			t.Errorf("unknown machine: %v", err)
		}
		var to []string
		r.o.DialExtra = func(_ context.Context, m remote.Machine, start bool) (*proto.Conn, error) {
			if start {
				t.Error("it may start a server")
			}
			to = append(to, m.Target)
			_, conn := clienttest.Start(t, nil)
			return conn, nil
		}
		for _, target := range []string{"", "one"} {
			open, err := r.Extra(r.at(target).ID)
			if err != nil {
				t.Fatal(err)
			}
			conn, err := open(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			_ = conn.Close()
		}
		if len(to) != 2 || to[1] != "one" {
			t.Errorf("connected to %q", to)
		}
	})
}
