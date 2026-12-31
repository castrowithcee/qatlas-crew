package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// updateWindow is the title of the window that asks about v1.1.0.
const updateWindow = whatsNew

// fakeUpdates imitates what the client of the machine gives the interface.
type fakeUpdates struct {
	*Updates
	latest           string // "" for none newer
	err, blocked     error
	looks, lookedNow int
}

func newUpdates(latest string) *fakeUpdates {
	u := &fakeUpdates{latest: latest}
	u.Updates = &Updates{
		Running:     "v1.0.0",
		Newer:       func() string { u.looks++; return u.latest },
		Look:        func() (string, bool, error) { u.lookedNow++; return u.latest, u.latest != "", u.err },
		Installable: func() error { return u.blocked },
	}
	return u
}

// updating starts the given look of the interface over a fresh fixture.
func updating(f *fixture, latest string) *fakeUpdates {
	u := newUpdates(latest)
	f.model.side.Updates = u.Updates
	f.run(f.model.Init())
	f.settle()
	return u
}

func TestNewVersionShowsInTheMenuRow(t *testing.T) {
	f := start(t, wide, 12, panes)
	updating(f, "v1.1.0")
	f.snapshot("update_hint")
	f.on("menu")
	f.wantEntries("Update to 1.1.0...", "Settings", "Actions", "Keys", "Go to", "Snippets", "Reload config", "Take the tour", "Doctor", "Leftover processes", "Detach")
}

func TestNewVersionShowsInTheNarrowView(t *testing.T) {
	f := startNarrow(t, 40, 12, panes)
	updating(f, "v1.1.0")
	f.snapshot("update_hint_narrow")
	f.line("do:update")
	f.asks(updateWindow)
	f.snapshot("update_ask_narrow")
}

func TestNoHintWithoutANewVersion(t *testing.T) {
	for _, width := range []int{wide, 40} {
		f := start(t, width, 30, panes)
		if width == 40 {
			f = startNarrow(t, width, 30, panes)
		}
		updating(f, "")
		if f.model.side.newVersion() != "" || strings.Contains(f.text(), newerSign) || f.model.switchText() != switchLabel {
			t.Error("a hint without a newer version")
		}
		if width == 40 {
			f.line("do:update")
			f.asks(noUpdate)
			continue
		}
		f.on("menu")
		f.wantEntries("Settings", "Actions", "Keys", "Go to", "Snippets", "Reload config", "Take the tour", "Doctor", "Leftover processes", "Check for updates...", "What's new", "Detach")
	}
}

func TestQuietLooksRepeat(t *testing.T) {
	f := start(t, wide, 12, panes)
	var waits []time.Duration
	var due tea.Msg
	f.model.after = func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		if msg, ok := fn(time.Time{}).(updateDue); ok {
			waits, due = append(waits, d), msg
		}
		return nil
	}
	u := updating(f, "")
	u.latest = "v1.1.0"
	f.send(due)
	if u.looks != 2 || len(waits) != 2 || waits[0] != updateEvery || f.model.side.newVersion() != "v1.1.0" {
		t.Errorf("%d looks, waits %v", u.looks, waits)
	}
}

func TestUpdateAsksAndLeaves(t *testing.T) {
	f := start(t, wide, 20, panes)
	u := updating(f, "v1.1.0")
	f.model.do("update")
	f.send(wakeMsg{})
	f.settle()
	f.asks(updateWindow)
	f.snapshot("update_ask")
	f.press("esc")
	if f.model.done || u.Chosen != "" {
		t.Fatal("the dialog was closed, but the client leaves")
	}
	f.model.do("update")
	f.settle()
	f.press("enter")
	if !f.model.done || u.Chosen != "v1.1.0" {
		t.Errorf("done %v, chosen %q", f.model.done, u.Chosen)
	}
}

// keptArea has unsaved work.
type keptArea struct {
	testArea
	work Work
}

func (a *keptArea) Unsaved() Work  { return a.work }
func (a *keptArea) Store() tea.Cmd { return nil }

func TestUpdateKeepsUnsavedWork(t *testing.T) {
	f := start(t, wide, 20, panes)
	u := updating(f, "v1.1.0")
	f.offer(&keptArea{testArea{title: "Files"}, WorkAtRisk})
	f.on("area:files")
	f.settle()
	ask := func() {
		f.model.do("update")
		f.settle()
		f.press("enter")
		f.asks("Detach?")
		if f.model.done {
			t.Fatal("unsaved work was dropped")
		}
	}
	ask()
	f.press("enter") // Cancel
	f.press("ctrl+b", "q")
	f.asks("Detach?")
	if u.Chosen != "" {
		t.Error("a later detach updates")
	}
	f.press("esc")
	ask()
	f.press("tab", "enter")
	if !f.model.done || u.Chosen != "v1.1.0" {
		t.Errorf("done %v, chosen %q", f.model.done, u.Chosen)
	}
}

func TestUpdateSaysWhyNot(t *testing.T) {
	tests := map[string]struct {
		latest       string
		err, blocked error
		want         string
	}{
		"none":    {want: "This is v1.0.0, there is no newer version."},
		"failure": {err: errors.New("look for a new version: no \x1bnetwork"), want: "look for a new version: no network"},
		"blocked": {latest: "v1.1.0", blocked: errors.New("not installed with the installer"),
			want: "not installed with the installer"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := start(t, wide, 20, panes)
			u := updating(f, "")
			u.latest, u.err, u.blocked = tt.latest, tt.err, tt.blocked
			f.model.do("update")
			f.settle()
			d, ok := f.model.pop.(*dialog)
			if !ok || d.title != noUpdate || d.lines[len(d.lines)-1] != tt.want || len(d.buttons) != 0 {
				t.Fatalf("dialog %+v", d)
			}
			f.press("enter")
			if f.model.done || u.lookedNow != 1 {
				t.Errorf("done %v after %d looks", f.model.done, u.lookedNow)
			}
		})
	}
}
