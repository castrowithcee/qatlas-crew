package ui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/notify"
)

// toasts takes all toasts that wait, in their order.
func (f *fixture) toasts() (out []notify.Toast) {
	for {
		t, ok := f.model.alerts.toasts.Shown()
		if !ok {
			return out
		}
		out = append(out, t)
		f.model.alerts.toasts.Close(f.model.now())
	}
}

func TestLargeToldInAPaneInSight(t *testing.T) {
	f := agents(t, wide, 24, spacesNamed("api", "web"))
	pane := f.client.Focused()
	space, _ := f.client.Tab()
	f.server.Told(space.ID, pane, api.LargeTold{Agent: "cla\x1b[31mude\u202e", Files: 2, Functions: 1})
	f.settle()
	f.wantScreen("Large files sent to cla[31mude", "api · 2 files, 1 function")
	f.server.Told(space.ID, pane, api.LargeTold{Agent: "codex", Files: 1, Unsent: true})
	f.settle()
	got := f.toasts()
	if len(got) != 2 || got[1].Title != "Large files not sent to codex" || got[1].Level != notify.Warning ||
		got[1].Body != "In its input field · api · 1 file" || got[1].Pane != string(pane) {
		t.Errorf("toasts: %+v", got)
	}
}

func TestLargeToldStaysBounded(t *testing.T) {
	f := agents(t, wide, 24, spacesNamed("api"))
	space, _ := f.client.Tab()
	for range 30 {
		f.server.Told(space.ID, f.client.Focused(), api.LargeTold{Agent: "claude", Functions: 2})
	}
	f.settle()
	if got := f.toasts(); len(got) < 2 || len(got) > 9 || !strings.HasSuffix(got[0].Body, "2 functions") {
		t.Errorf("%d toasts: %+v", len(got), got)
	}
}

func TestLargeToldOfAnotherMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.goTo("one")
		pane := f.model.client.Focused()
		space, _ := f.model.client.Tab()
		name := space.Name
		f.goTo("")
		f.servers["one"].Told(space.ID, pane, api.LargeTold{Agent: "claude", Files: 1})
		f.settle()
		got := f.toasts()
		if len(got) != 1 || !strings.HasPrefix(got[0].Body, "one · "+name) || !strings.HasSuffix(got[0].Body, " · 1 file") || got[0].Pane != string(f.id("one")+keySign)+string(pane) {
			t.Errorf("toasts: %+v", got)
		}
	})
}
