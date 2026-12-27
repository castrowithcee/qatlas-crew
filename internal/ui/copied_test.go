package ui

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// hints is how often the screen says that text was copied.
func (f *fixture) hints() int {
	f.t.Helper()
	return strings.Count(f.screen(), copiedText)
}

// clipped waits for text on the clipboard.
func (f *fixture) clipped() {
	f.t.Helper()
	testutil.WaitFor(f.t, deadline, "the clipboard", func() bool {
		f.send(wakeMsg{})
		return len(f.copies) > 0
	})
}

func TestEveryWayToCopySaysSo(t *testing.T) {
	ways := map[string]func(f *fixture, ids []state.ID){
		"drag":         func(f *fixture, _ []state.ID) { f.send(press(1, 1), move(5, 1), release(9, 1)) },
		"double click": func(f *fixture, _ []state.ID) { f.click(2, 1); f.click(2, 1) },
		"copy mode": func(f *fixture, _ []state.ID) {
			f.server.Answer(api.MethodPaneCopyMode, func(json.RawMessage) (any, string) {
				return api.CopyResult{Text: "copied"}, ""
			})
			f.press("ctrl+b", "[", "y")
		},
		"link": func(f *fixture, _ []state.ID) {
			f.model.open = func(string) error { return errors.New("no browser") }
			f.server.Link("https://example.invalid/x")
			f.send(tea.MouseClickMsg{Button: tea.MouseLeft, Mod: tea.ModCtrl, X: left + 5, Y: 2},
				tea.MouseReleaseMsg{Button: tea.MouseLeft, Mod: tea.ModCtrl, X: left + 5, Y: 2})
		},
		"area":    func(f *fixture, _ []state.ID) { areaHost{m: f.model}.Copy("a path") },
		"program": func(f *fixture, ids []state.ID) { f.server.Copy(ids[1], "from the program") },
	}
	for name, copy := range ways {
		t.Run(name, func(t *testing.T) {
			f, ids := shown(t, nil)
			f.server.Selected("see")
			copy(f, ids)
			f.clipped()
			if got := f.hints(); got != 1 || len(f.copies) != 1 {
				t.Errorf("%d hints for %q", got, f.copies)
			}
			f.send(copiedMsg{f.model.hint.n})
			if f.hints() != 0 {
				t.Error("the hint stays")
			}
		})
	}
}

func TestCopyingThePromptSaysSo(t *testing.T) {
	f, _ := claude(t, wide, 24)
	f.send(keys("ctrl+e")...)
	f.settle()
	for y, line := range strings.Split(f.screen(), "\n") {
		if before, _, ok := strings.Cut(line, "Copy all"); ok {
			f.tap(f.model.method.StringWidth(before)+1, y)
			break
		}
	}
	f.clipped()
	if f.hints() != 1 || f.model.prompt() == nil {
		t.Errorf("shows\n%s", f.screen())
	}
}

func TestNoHintWithoutText(t *testing.T) {
	f, _ := shown(t, nil)
	f.server.Selected("")
	f.send(press(1, 1), move(5, 1), release(9, 1))
	f.settle()
	if f.hints() != 0 {
		t.Error("an empty selection says that it was copied")
	}
	f.wantCopies()
}

func TestHintSwitchedOff(t *testing.T) {
	f, _ := shown(t, nil)
	set := config.Default().Notify
	f.model.side.Alerts = &Alerts{Settings: func() config.Notify { return set }}
	areaHost{m: f.model}.Copy("one")
	f.settle()
	if f.hints() != 1 {
		t.Fatal("no hint by default")
	}
	set.Copied = false
	f.model.hint = copyHint{}
	areaHost{m: f.model}.Copy("two")
	f.settle()
	if f.hints() != 0 {
		t.Error("the hint shows although it is off")
	}
	f.wantCopies("one", "two")
}

func TestCopyingAgainStartsTheTimeAnew(t *testing.T) {
	f, _ := shown(t, nil)
	var waits []time.Duration
	f.model.after = func(d time.Duration, _ func(time.Time) tea.Msg) tea.Cmd {
		waits = append(waits, d)
		return nil
	}
	areaHost{m: f.model}.Copy("one")
	f.settle()
	first := f.model.hint.n
	areaHost{m: f.model}.Copy("two")
	f.settle()
	if len(waits) != 2 || waits[0] != 2*time.Second || waits[1] != 2*time.Second {
		t.Errorf("waits %v", waits)
	}
	f.send(copiedMsg{first})
	if f.hints() != 1 {
		t.Error("the end of the first hint took the second one away")
	}
}

func TestHintPositions(t *testing.T) {
	f, _ := shown(t, nil)
	set := config.Default().Notify
	f.model.side.Alerts = &Alerts{Settings: func() config.Notify { return set }}
	f.model.hint.shows = true
	area := Rect{10, 5, 60, 20}
	w := len(copiedText) + 4
	for at, want := range map[config.Position]Rect{
		config.TopLeft: {10, 5, w, 3}, config.TopCenter: {10 + (60-w)/2, 5, w, 3}, config.TopRight: {70 - w, 5, w, 3},
		config.BottomLeft: {10, 22, w, 3}, config.BottomCenter: {10 + (60-w)/2, 22, w, 3}, config.BottomRight: {70 - w, 22, w, 3},
	} {
		set.CopiedPosition = at
		if got := f.model.copiedBox(area, nil); got != want {
			t.Errorf("%s: %v, want %v", at, got, want)
		}
		// Whatever is said already stays readable.
		said := []Rect{{10, 5, 60, 2}, {10, 24, 60, 1}, {10, 22, 60, 2}}
		got := f.model.copiedBox(area, said)
		if got.Height == 0 || overlap(got, said[0]) || overlap(got, said[1]) || overlap(got, said[2]) {
			t.Errorf("%s: %v covers one of %v", at, got, said)
		}
	}
	if got := f.model.copiedBox(Rect{0, 0, 60, 4}, []Rect{{0, 2, 60, 2}}); got.Height != 0 {
		t.Errorf("no room, yet at %v", got)
	}
}

func TestHintTakesNoClicks(t *testing.T) {
	f, ids := shown(t, nil)
	f.server.Selected("see")
	areaHost{m: f.model}.Copy("x")
	f.settle()
	l := f.model.layout().panes
	r := f.model.copiedBox(l, nil)
	f.requests()
	f.tap(r.X+1, r.Y+1)
	f.clock.advance(2 * DoubleClickWindow)
	f.tap(r.X+r.Width-2, r.Y+1)
	if got := strings.Join(f.requests(), "\n"); !strings.Contains(got, string(ids[2])) {
		t.Errorf("the pane below the hint got %q", got)
	}
}

func TestHintOnTheScreen(t *testing.T) {
	for name, width := range map[string]int{"copied": wide, "copied_narrow": 40} {
		f := startNarrow(t, width, 14, func(s *state.Session) {
			sp, _ := s.FindSpace(s.NewSpace("work", ""))
			if _, err := s.NewTab(sp.ID, "", ""); err != nil {
				t.Fatal(err)
			}
		})
		areaHost{m: f.model}.Copy("x")
		f.snapshot(name)

		set := config.Default().Notify
		set.Delivery = config.DeliveryCrew
		f.model.side.Alerts = &Alerts{Settings: func() config.Notify { return set }, System: &teller{}}
		hidden := f.model.space().Tabs[1].PaneIDs()[0]
		f.reports(hidden, api.AgentWorking)
		f.later(time.Second)
		f.reports(hidden, api.AgentBlocked)
		f.later(time.Second)
		if f.toast() == "" {
			t.Fatal("no message about the agent")
		}
		f.snapshot(name + "_agent")
	}
}
