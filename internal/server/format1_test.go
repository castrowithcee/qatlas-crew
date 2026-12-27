package server

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// format1Focus are the sessions that an earlier version saved, with the pane each
// client of it had in sight and focused.
var format1Focus = map[string]state.ID{
	"one": "pn_4", "two": "pn_7", "four": "pn_6", "zoom": "pn_5", "cover": "pn_8", "group": "pn_7", "agent": "pn_5", "stacks": "pn_9",
}

// putFormat1 puts such a session into the folder of a server and returns its panes.
func putFormat1(t *testing.T, name, dir string) (panes []state.ID) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "state", "testdata", "format1", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	real := func(raw []byte, old, now string) []byte {
		return bytes.ReplaceAll(raw, []byte(old), bytes.Trim(encode(filepath.ToSlash(now)), `"`))
	}
	home := t.TempDir()
	for _, folder := range []string{"project", "project-login"} {
		if err := os.Mkdir(filepath.Join(home, folder), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	raw = real(real(raw, "/home/alex/state", dir), "/home/alex", home)
	var file struct {
		Data struct{ Panes map[state.ID]any }
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return slices.Sorted(maps.Keys(file.Data.Panes))
}

// checkFormat1 checks that every pane has a tab of its own and the focus is kept.
func checkFormat1(t *testing.T, st api.State, panes []state.ID, focus state.ID) {
	t.Helper()
	var have []state.ID
	for _, sp := range st.Spaces {
		for _, tab := range sp.Tabs {
			if len(tab.PaneIDs()) != 1 {
				t.Errorf("tab %s", encode(tab))
			}
			have = append(have, tab.PaneIDs()...)
		}
	}
	if slices.Sort(have); !slices.Equal(have, panes) || st.Notice != "" {
		t.Errorf("panes %v, want %v, notice %q", have, panes, st.Notice)
	}
	at(t, st, focus)
}

func envOf(term *fakeTerm, name string) string {
	for _, kv := range term.opts.Env {
		if v, ok := strings.CutPrefix(kv, name+"="); ok {
			return v
		}
	}
	return ""
}

func TestFormat1AfterARestart(t *testing.T) {
	for name, focus := range format1Focus {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			panes := putFormat1(t, name, dir)
			old := savedState(dir)
			fake := newFake()
			s := startSaved(t, fake, dir, time.Hour)
			if name == "cover" { // the editor does not start again, and shows what it was opened from
				panes, focus = slices.DeleteFunc(panes, func(id state.ID) bool { return id == "pn_8" }), "pn_7"
			}
			started := map[state.ID]*fakeTerm{}
			for range panes {
				term := fake.next(t)
				started[state.ID(envOf(term, "QCREW_PANE_ID"))] = term
			}
			c, _ := s.attach(120, 40)
			testutil.WaitFor(t, deadline, "the panes", func() bool { return len(c.state().Panes) == len(panes) })
			st := c.state()
			checkFormat1(t, st, panes, focus)
			for _, tab := range st.Spaces[0].Tabs {
				if got := envOf(started[tab.PaneIDs()[0]], "QCREW_TAB_ID"); got != string(tab.ID) {
					t.Errorf("the program in tab %s was told %q", tab.ID, got)
				}
			}
			switch name {
			case "agent":
				started["pn_5"].waitInput(t, "claude --resume 00000000-0000-4000-8000-000000000001\r")
			case "two":
				started["pn_7"].waitInput(t, "make watch")
			}
			s.stop()
			if got := savedState(dir); !strings.HasPrefix(got, `{"format":2,`) {
				t.Errorf("saved %s", got)
			}
			kept, _ := filepath.Glob(filepath.Join(dir, "history", "*.json"))
			if len(kept) != 1 {
				t.Fatalf("older states %v", kept)
			}
			if raw, _ := os.ReadFile(kept[0]); string(raw) != old {
				t.Errorf("the state before is kept as %s", raw)
			}

			fake = newFake()
			s = startSaved(t, fake, dir, time.Hour)
			c, _ = s.attach(120, 40)
			checkFormat1(t, c.state(), panes, focus)
		})
	}
}

// The programs go on in the next server, which has never started one of them.
func TestFormat1AfterAHandover(t *testing.T) {
	for name, focus := range format1Focus {
		t.Run(name, func(t *testing.T) {
			fake := newFake()
			h := startHolder(t, fake, 0)
			panes := putFormat1(t, name, h.dir)
			before := h.client()
			running := map[state.ID]*fakeTerm{}
			for _, id := range panes {
				term, err := before.Start(string(id), pty.Options{Command: []string{"program"}})
				if err != nil {
					t.Fatal(err)
				}
				running[id] = fake.next(t)
				term.Detach()
			}
			for range 2 {
				s := h.server()
				c, _ := s.attach(120, 40)
				st := c.state()
				checkFormat1(t, st, panes, focus)
				for id, term := range running {
					term.print(t, "output of "+string(id))
					c.must(api.MethodPaneInput, api.PaneInput{Pane: id, Data: []byte("to " + string(id) + ";")}, nil)
					term.waitInput(t, "to "+string(id)+";")
				}
				if name == "agent" {
					if tab := st.Spaces[0].Tabs[1]; tab.Pane("pn_5").AgentName != "reviewer" {
						t.Errorf("agent %s", encode(tab))
					}
				}
				s.leave()
			}
			if len(fake.started) > 0 {
				t.Errorf("%d programs were started", len(fake.started))
			}
			if name != "cover" {
				return
			}
			s := h.server()
			c, _ := s.attach(120, 40)
			running["pn_8"].exit(pty.Result{})
			testutil.WaitFor(t, deadline, "the editor to go", func() bool { return len(c.state().Panes) == len(panes)-1 })
			at(t, c.state(), "pn_7")
		})
	}
}
