package files

import (
	"encoding/json"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// A draft on its way when the connection ends is at risk, and the next
// connection stores it.
func TestDraftSurvivesTheConnection(t *testing.T) {
	d := demo()
	f := editing(t, 100, 24, d, mainGo)
	f.press(tea.Key{Code: 'X', Text: "X"})
	f.server.Answer(api.MethodDraftWrite, func(json.RawMessage) (any, string) { return clienttest.Silent, "" })
	f.pause()
	if got := f.area.Unsaved(""); got != ui.WorkPending {
		t.Fatalf("the draft is in state %d", got)
	}
	text := f.text()
	f.client.Close()
	f.client.GiveUp()
	if got := f.area.Unsaved(""); got != ui.WorkAtRisk {
		t.Errorf("without a connection the draft is in state %d", got)
	}
	f.area.Store()
	if got := f.area.Unsaved(""); got != ui.WorkAtRisk {
		t.Errorf("nothing can store it, but it is in state %d", got)
	}

	next, conn := clienttest.Start(t, func(s *state.Session) { s.NewSpace("demo", "") })
	d.serve(next)
	c, err := client.Attach(conn, api.Size{Cols: 80, Rows: 24}, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	f.area.Reconnect(c)
	f.area.Store()
	testutil.WaitFor(t, deadline, "the draft", func() bool {
		if err := c.Sync(); err != nil {
			t.Fatal(err)
		}
		return f.area.Unsaved("") == ui.WorkStored
	})
	if f.text() != text {
		t.Errorf("the editor holds %q, want %q", f.text(), text)
	}
}
