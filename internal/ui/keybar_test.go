package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// waitForBar presses the prefix and lets its wait pass.
func (f *fixture) waitForBar() {
	f.t.Helper()
	f.press("ctrl+b")
	f.send(keyBarMsg{f.model.keys.n})
	if !f.model.keys.shows {
		f.t.Fatal("no bar after the prefix")
	}
}

// barKeys are the buttons of the bar as "key label".
func (f *fixture) barKeys() []string {
	var out []string
	_, buttons := f.model.keyBarLayout()
	for _, b := range buttons {
		out = append(out, b.key+" "+b.label)
	}
	return out
}

func (f *fixture) tapBar(label string) {
	f.t.Helper()
	_, buttons := f.model.keyBarLayout()
	for _, b := range buttons {
		if b.label == label {
			f.tap(b.at.X, b.at.Y)
			return
		}
	}
	f.t.Fatalf("no %q in %q", label, f.barKeys())
}

func TestQuickSecondKeyNeverShowsTheBar(t *testing.T) {
	f := start(t, wide, 25, panes)
	var waits []time.Duration
	f.model.after = func(d time.Duration, _ func(time.Time) tea.Msg) tea.Cmd {
		waits = append(waits, d)
		return nil
	}
	f.press("ctrl+b")
	if f.model.keys.shows || len(waits) != 1 || waits[0] != keyBarDelay {
		t.Fatalf("shows %t, waits %v", f.model.keys.shows, waits)
	}
	first := f.model.keys.n
	f.press("z")
	f.want(target2(api.MethodPaneZoom, f.paneIDs()[0]))
	f.send(keyBarMsg{first}) // comes late
	if f.model.keys.shows {
		t.Error("the bar shows after the action")
	}
	f.press("ctrl+b")
	f.send(keyBarMsg{first})
	if f.model.keys.shows {
		t.Error("the wait of an older prefix shows the bar")
	}
}

func TestSlowSecondKeyActsAndClosesTheBar(t *testing.T) {
	f := start(t, wide, 25, panes)
	room := f.model.room
	f.waitForBar()
	f.press("z")
	f.want(target2(api.MethodPaneZoom, f.paneIDs()[0]))
	if f.model.keys.shows || f.model.room != room {
		t.Errorf("shows %t, room %v, was %v", f.model.keys.shows, f.model.room, room)
	}
}

func TestBarCloses(t *testing.T) {
	f := start(t, wide, 25, panes)
	for name, closes := range map[string]func(){
		"esc": func() { f.press("esc") }, "unknown key": func() { f.press("y") },
		"button": func() { f.tapBar("Close") }, "click beside": func() { f.tap(left+50, 5) },
	} {
		f.waitForBar()
		closes()
		f.want() // nothing reaches the program, and no pane gets the focus
		if f.model.keys.shows || f.model.prefix {
			t.Errorf("%s: the bar stays", name)
		}
	}
	f.waitForBar()
	box := f.model.keyBarBox()
	f.tap(box.Width-1, box.Y)
	if !f.model.keys.shows {
		t.Error("a click between the buttons closes the bar")
	}
}

// Every button does the same as its key.
func TestBarActsByKeyAndClick(t *testing.T) {
	setup := func() *fixture {
		f := start(t, wide, 25, panes)
		f.model.areas.list = []Area{&testArea{title: "Files", available: true}}
		f.server.Describe(api.Pane{ID: f.paneIDs()[0], Status: api.StatusRunning, Agent: promptAgent})
		f.settle()
		f.requests()
		f.waitForBar()
		return f
	}
	effect := func(f *fixture) string {
		return fmt.Sprint(f.requests(), f.model.pop != nil, f.title(), f.model.areas.open, f.model.side.Hidden,
			f.model.picker != nil, f.model.prompt != nil, f.model.done, f.model.mode.kind)
	}
	f := setup()
	idle := effect(f)
	for _, b := range f.barKeys() {
		key, label, _ := strings.Cut(b, " ")
		if key == "esc" {
			continue
		}
		byKey, byClick := setup(), setup()
		byKey.press(key)
		byClick.tapBar(label)
		if label == "Detach" {
			if !byKey.model.done || !byClick.model.done {
				t.Error("detaching does not end the client")
			}
			continue
		}
		// The ids of two sessions differ.
		normal := func(f *fixture) string {
			out := effect(f)
			for i, id := range f.paneIDs() {
				out = strings.ReplaceAll(out, string(id), fmt.Sprint("pane", i))
			}
			sp, tab := f.client.Tab()
			return strings.NewReplacer(string(sp.ID), "space", string(tab.ID), "tab").Replace(out)
		}
		a, c := normal(byKey), normal(byClick)
		if a != c || a == idle {
			t.Errorf("%s: the key does %s, the click %s", b, a, c)
		}
	}
}

func TestBarShowsTheKeysInEffect(t *testing.T) {
	f := start(t, wide, 25, panes)
	ownKeys(t, f, "  zoom: [ctrl+alt+z, prefix+y]\n  new_tab: alt+t\n  detach: \"\"\n")
	f.waitForBar()
	got := f.barKeys()
	for _, want := range []string{"y Zoom", "alt+t New tab", "x Close pane"} {
		if !slices.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
	for _, b := range got {
		if strings.HasSuffix(b, "Detach") {
			t.Errorf("an action without a key shows: %q", b)
		}
	}
	f.send(alt('t')) // works after the prefix too
	f.press("enter")
	f.want(fmt.Sprintf(`tab.create {"space":%q,"focus":true}`, f.client.Spaces()[0].ID))
}

func TestBarLeavesOutWhatDoesNothing(t *testing.T) {
	f := start(t, wide, 25, onePane)
	f.waitForBar()
	for _, b := range f.barKeys() {
		_, label, _ := strings.Cut(b, " ")
		if slices.Contains([]string{"Zoom", "Next area", "Edit prompt"}, label) {
			t.Errorf("%q shows", b)
		}
	}
	for _, a := range barActions {
		if a.action != actPrompt && !slices.ContainsFunc(config.Actions, func(c config.Action) bool { return c.Name == a.action }) {
			t.Errorf("unknown action %q", a.action)
		}
	}
}

func TestBarLeavesOutAKeyThatDoesSomethingElseAfterThePrefix(t *testing.T) {
	f := start(t, wide, 25, panes)
	f.server.Describe(api.Pane{ID: f.paneIDs()[0], Status: api.StatusRunning, Agent: promptAgent})
	ownKeys(t, f, "  new_tab: alt+t\n  zoom: prefix+alt+t\n  help: prefix+ctrl+e\n")
	f.waitForBar()
	got := f.barKeys()
	if !slices.Contains(got, "alt+t Zoom") || slices.Contains(got, "alt+t New tab") || slices.Contains(got, "ctrl+e Edit prompt") {
		t.Errorf("shows %q", got)
	}
}

func TestBarStaysBelowAMenu(t *testing.T) {
	f := start(t, wide, 25, panes)
	f.press("ctrl+b")
	f.rightClick("pane:" + string(f.paneIDs()[0]))
	f.send(keyBarMsg{f.model.keys.n})
	if box := f.model.keyBarBox(); f.model.pop == nil || box.Height != 0 {
		t.Errorf("the bar shows at %v", box)
	}
}

func TestBarOnTheScreen(t *testing.T) {
	for name, width := range map[string]int{"keybar": wide, "keybar_narrow": 40} {
		f := startNarrow(t, width, 16, func(s *state.Session) { panes(s) })
		f.show(f.paneIDs()[0], cursorAt(1, 1), "left", "pane")
		f.waitForBar()
		f.snapshot(name)
	}
}
