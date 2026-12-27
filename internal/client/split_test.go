package client

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// older is a server of v0.3.0 with two tabs, of which the first is divided.
type older struct {
	panes  []state.ID // of the tab tb_2
	tab    state.ID
	focus  state.ID // in tb_2
	zoomed bool
	asked  []string
}

func (o *older) state() json.RawMessage {
	node := func(id state.ID) string { return fmt.Sprintf(`{"pane":{"id":%q,"name":"name of %s"}}`, id, id) }
	root := node(o.panes[len(o.panes)-1])
	for _, id := range slices.Backward(o.panes[:len(o.panes)-1]) {
		root = fmt.Sprintf(`{"axis":1,"ratio":0.5,"first":%s,"second":%s}`, node(id), root)
	}
	zoomed, at := "", o.focus
	if o.zoomed && len(o.panes) > 1 {
		zoomed = string(o.focus)
	}
	if o.tab == "tb_8" {
		at = "pn_9"
	}
	return json.RawMessage(fmt.Sprintf(`{"seq":1,"agent_status":{"tb_2":"blocked"},
		"panes":[{"id":"pn_3"},{"id":"pn_4","agent_status":"working"},{"id":"pn_5","agent_status":"blocked"},{"id":"pn_9"}],
		"view":{"client":"c1","space":"sp_1","tab":%q,"pane":%q},
		"spaces":[{"id":"sp_1","name":"a","tabs":[{"id":"tb_2","name":"dev","root":%s,"zoomed":%q,"cols":80,"rows":24},
			{"id":"tb_8","name":"","root":{"pane":{"id":"pn_9"}},"cols":80,"rows":24}]}]}`, o.tab, at, root, zoomed))
}

func attachOlder(t *testing.T) (*older, *Client) {
	t.Helper()
	o := &older{panes: []state.ID{"pn_3", "pn_4", "pn_5"}, tab: "tb_2", focus: "pn_4"}
	s, conn := clienttest.Start(t, nil)
	for method, do := range map[string]func(id state.ID) bool{
		api.MethodClientAttach: func(state.ID) bool { return true },
		api.MethodStateGet:     func(state.ID) bool { return true },
		api.MethodTabSelect:    func(id state.ID) bool { o.tab = id; return id == "tb_2" || id == "tb_8" },
		api.MethodTabClose:     func(state.ID) bool { return false }, // would end three programs
		api.MethodCloseCheck:   func(id state.ID) bool { return slices.Contains(o.panes, id) },
		api.MethodPaneFocus: func(id state.ID) bool {
			o.tab, o.focus = "tb_2", id
			return slices.Contains(o.panes, id)
		},
		api.MethodPaneClose: func(id state.ID) bool {
			i := slices.Index(o.panes, id)
			o.panes = slices.Delete(o.panes, i, i+1)
			o.focus = o.panes[0]
			return true
		},
	} {
		s.Answer(method, func(params json.RawMessage) (any, string) {
			var at api.Target
			if params != nil {
				_ = json.Unmarshal(params, &at)
			}
			if method != api.MethodStateGet && method != api.MethodClientAttach {
				o.asked = append(o.asked, method+" "+string(at.ID))
			}
			if !do(at.ID) {
				return nil, api.CodeInvalid
			}
			return o.state(), ""
		})
	}
	c, err := Attach(conn, api.Size{Cols: 80, Rows: 24}, "/work")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return o, c
}

func TestEachPaneOfAnOlderServerIsATab(t *testing.T) {
	for _, zoomed := range []bool{false, true} {
		o, c := attachOlder(t)
		o.zoomed = zoomed
		settle(t, c)
		ids := func() (out []string) {
			for _, tab := range c.Spaces()[0].Tabs {
				out = append(out, string(tab.ID)+" "+tab.Name+" "+string(tab.Pane.ID))
			}
			return out
		}
		want := []string{"tb_2 dev pn_3", "tb_2.pn_4 name of pn_4 pn_4", "tb_2.pn_5 name of pn_5 pn_5", "tb_8  pn_9"}
		if got := ids(); !slices.Equal(got, want) {
			t.Fatalf("tabs %q", got)
		}
		wantView(t, "at first", c, "tb_2.pn_4", []state.ID{"tb_2.pn_4"}, "tb_2.pn_4")
		if a, b := c.AgentStatus("tb_2"), c.AgentStatus("tb_2.pn_5"); a != "" || b != api.AgentBlocked {
			t.Errorf("agents %q and %q", a, b)
		}
		// Every one of them can be shown, also the first, whose ID the server has for all.
		for _, tab := range []state.ID{"tb_2", "tb_2.pn_5", "tb_8", "tb_2.pn_4", "tb_8", "tb_2"} {
			c.Act(api.MethodTabSelect, api.Target{ID: tab})
			settle(t, c)
			wantView(t, "selected", c, tab, []state.ID{tab}, tab)
		}
		if got := strings.Join(o.asked, ", "); got != "pane.focus pn_3, pane.focus pn_5, tab.select tb_8, pane.focus pn_4, tab.select tb_8, pane.focus pn_3" {
			t.Errorf("asked for %s", got)
		}

		o.asked = nil
		for _, tab := range []state.ID{"tb_2", "tb_2.pn_5"} { // tb_2 is what is left then
			c.Call(api.MethodCloseCheck, api.Target{ID: tab}, func(_ json.RawMessage, err error) {
				if err != nil {
					t.Error(err)
				}
			})
			c.Act(api.MethodTabClose, api.Target{ID: tab})
			settle(t, c)
		}
		if got := strings.Join(o.asked, ", "); got != "close.check pn_3, pane.close pn_3, close.check pn_5, pane.close pn_5" {
			t.Errorf("asked for %s", got)
		}
		if got := ids(); !slices.Equal(got, []string{"tb_2 dev pn_4", "tb_8  pn_9"}) {
			t.Errorf("tabs %q", got)
		}
		wantView(t, "after closing", c, "tb_2", []state.ID{"tb_2"}, "tb_2")
	}
}

// The server tells of a change of the focus without its state.
func TestViewFollowsTheFocusInAnOlderServer(t *testing.T) {
	_, c := attachOlder(t)
	settle(t, c)
	params, _ := json.Marshal(api.Event{Client: "c1", Space: "sp_1", Tab: "tb_2", Pane: "pn_5"})
	c.takeEvent(&proto.Message{Kind: proto.KindEvent, Seq: 2, Method: state.EvClientFocus, Params: params})
	if _, tab := c.Tab(); tab == nil || tab.ID != "tb_2.pn_5" || c.want != 0 {
		t.Errorf("view %+v", c.view)
	}
}
