package client

import (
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
