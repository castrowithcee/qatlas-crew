package client

import (
	"errors"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func TestOpenTabWithoutATerminal(t *testing.T) {
	_, c := attach(t, oneSpace)
	settle(t, c)
	sp, home := c.Tab()
	var made, again api.TabOpened
	open := func(out *api.TabOpened) {
		t.Helper()
		c.OpenTab(api.TabOpen{Kind: state.KindFiles, Space: sp.ID}, func(o api.TabOpened, err error) {
			if *out = o; err != nil {
				t.Error(err)
			}
		})
		settle(t, c)
	}
	open(&made)
	wantView(t, "opened", c, made.Tab, []state.ID{made.Tab}, made.Tab)
	if _, tab := c.Tab(); !c.OpensTabs() || tab.Kind != state.KindFiles || tab.Dir == "" {
		t.Errorf("tab %+v", tab)
	}
	if c.Focused() != "" || c.Terminal() != home.Pane.ID {
		t.Errorf("focused %q, terminal %q", c.Focused(), c.Terminal())
	}
	// The view goes there and back without another state.
	for _, id := range []state.ID{home.ID, made.Tab} {
		before := c.lastID
		c.Send(api.MethodTabSelect, api.Target{ID: id})
		wantView(t, "selected", c, id, []state.ID{id}, id)
		if c.lastID != before+1 {
			t.Errorf("%d requests to follow the view", c.lastID-before)
		}
	}
	open(&again)
	if again.Tab != made.Tab || len(c.Spaces()[0].Tabs) != 2 {
		t.Errorf("opened %+v, then %+v", made, again)
	}
}

func TestMirror(t *testing.T) {
	s, c := attach(t, func(s *state.Session) {
		s.NewSpace("here", "")
		s.NewSpace("there", "")
	})
	settle(t, c)
	here, agent := c.Spaces()[0], c.Spaces()[1].Tabs[0]
	home := here.Tabs[0].ID
	c.Act(api.MethodTabSelect, api.Target{ID: home})
	var made api.TabOpened
	open := func(p api.TabOpen) {
		t.Helper()
		p.Space = here.ID
		c.OpenTab(p, func(o api.TabOpened, err error) {
			if made = o; err != nil {
				t.Error(err)
			}
		})
		settle(t, c)
	}
	open(api.TabOpen{Kind: state.KindMirror, Of: agent.Pane.ID, Side: api.Right})
	wantView(t, "opened", c, made.Tab, []state.ID{home, made.Tab}, home, made.Tab)
	sp, tab := c.Tab()
	there, own := c.Home(c.Focused())
	if !c.Mirrors() || sp.ID != here.ID || c.Focused() != agent.Pane.ID || own.ID != agent.ID || c.TabName(sp, tab) != "there" {
		t.Errorf("tab %+v of %+v", tab, own)
	}
	// The view goes there and back without another state.
	for _, id := range []state.ID{home, made.Tab} {
		before := c.lastID
		c.Send(api.MethodTabSelect, api.Target{ID: id})
		wantView(t, "selected", c, id, []state.ID{home, made.Tab}, home, made.Tab)
		if c.lastID != before+1 {
			t.Errorf("%d requests to follow the view", c.lastID-before)
		}
	}
	s.Describe(api.Pane{ID: agent.Pane.ID, Agent: "claude", AgentStatus: api.AgentBlocked, Dir: "/there"})
	settle(t, c)
	if got := c.AgentStatus(made.Tab); got != api.AgentBlocked || c.AgentStatus(here.ID) != "" {
		t.Errorf("status %q, in the space %q", got, c.AgentStatus(here.ID))
	}
	mirror := made.Tab
	open(api.TabOpen{Kind: state.KindGit, Of: mirror})
	if _, tab := c.Tab(); tab.Dir != "/there" || !tab.Away {
		t.Errorf("git %+v", tab)
	}
	s.Change(func(s *state.Session) { _ = s.RenameSpace(there.ID, "far") })
	settle(t, c)
	if name := c.TabName(c.Spaces()[0], c.Spaces()[0].ShowingPane(agent.Pane.ID)); name != "far" {
		t.Errorf("called %q", name)
	}
}

func TestOlderServerHasNoMirrors(t *testing.T) {
	_, conn := clienttest.Start(t, oneSpace, proto.CapTabMirrors)
	c, err := Attach(conn, api.Size{Cols: 80, Rows: 24}, "/work")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	for _, p := range []api.TabOpen{{Kind: state.KindMirror, Of: "pn_1"}, {Kind: state.KindFiles, Of: "pn_1"}} {
		var got error
		c.OpenTab(p, func(_ api.TabOpened, err error) { got = err })
		if !errors.Is(got, ErrNoMirrors) {
			t.Errorf("%+v: %v", p, got)
		}
	}
	if c.Mirrors() || !c.OpensTabs() || !c.Diffs() {
		t.Errorf("mirrors %v, tabs %v, diffs %v", c.Mirrors(), c.OpensTabs(), c.Diffs())
	}
}

func TestOlderServerOpensNoTabs(t *testing.T) {
	_, conn := clienttest.Start(t, oneSpace, proto.CapTabKinds)
	c, err := Attach(conn, api.Size{Cols: 80, Rows: 24}, "/work")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	if c.OpensTabs() || c.Terminal() != c.Focused() || c.Focused() == "" {
		t.Errorf("opens %v, terminal %q, focused %q", c.OpensTabs(), c.Terminal(), c.Focused())
	}
}
