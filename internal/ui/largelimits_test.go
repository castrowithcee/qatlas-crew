package ui

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// limitsServer imitates overview.limits and notes the changes.
type limitsServer struct {
	mu      sync.Mutex
	answer  api.OverviewLimits
	changes []api.OverviewLimitsChange
}

func someLimits() *limitsServer {
	all, own, off := 600, 700, api.LimitOff
	rules := []api.OverviewLimitRule{{Rule: "lines-code", Default: 500, All: &all, Project: &own},
		{Rule: "chars-code", Default: off}, {Rule: "lines-test", Default: 1000}, {Rule: "chars-test", Default: off},
		{Rule: "lines-markdown", Default: 300}, {Rule: "chars-markdown", Default: 20000}, {Rule: "lines-other", Default: off},
		{Rule: "chars-other", Default: off}, {Rule: "func-lines", Default: 60}, {Rule: "func-complexity", Default: 15}}
	return &limitsServer{answer: api.OverviewLimits{Project: "/work/shop-api", Show: true, Rules: rules,
		Skip: []string{"vendor/"}, ProjectSkip: []string{"web/gen\x1b[31m/"},
		Allowed: []api.OverviewAllowed{{Path: "docs/a\u202eb.md", Reason: "one document", Limits: []api.OverviewAllowedLimit{
			{Rule: "chars-markdown", Value: 38910}}}}}}
}

func (s *limitsServer) read(json.RawMessage) (any, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.answer, ""
}

func (s *limitsServer) write(raw json.RawMessage) (any, string) {
	var p api.OverviewLimitsChange
	_ = json.Unmarshal(raw, &p)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.changes = append(s.changes, p)
	return s.answer, ""
}

func (s *limitsServer) last(t *testing.T, f *fixture, n int) api.OverviewLimitsChange {
	t.Helper()
	f.settle()
	s.mu.Lock()
	count := len(s.changes)
	s.mu.Unlock()
	if count != n {
		t.Fatalf("%d changes, want %d", count, n)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changes[n-1]
}

// showLimits opens the section of the limits.
func showLimits(t *testing.T, width, height int, s *limitsServer) *fixture {
	t.Helper()
	f, _ := startSettings(t, width, height, "format: 1\n")
	f.server.Answer(api.MethodOverviewLimits, s.read)
	f.server.Answer(api.MethodOverviewSetLimits, s.write)
	f.model.openSettingsAt(limitsSection)
	f.send(wakeMsg{})
	f.settle()
	return f
}

// pressControl runs the control with this label, the nth of those with it.
func (f *fixture) pressControl(label string, nth int) {
	f.t.Helper()
	p := f.model.pop.(*settingsPage)
	var labels []string
	for i, c := range p.layout(f.model).controls {
		labels = append(labels, c.label)
		if c.label == label {
			if nth == 0 {
				p.run(f.model, i)
				f.send(wakeMsg{})
				return
			}
			nth--
		}
	}
	f.t.Fatalf("no control %q in %q", label, labels)
}

func TestLargeLimitsScreens(t *testing.T) {
	for _, width := range []int{40, 100, 160} {
		f := showLimits(t, width, 60, someLimits())
		f.snapshot("settings_limits" + strconv.Itoa(width))
		f.pressControl("Only shop-api", 0)
		f.snapshot("settings_limits_project" + strconv.Itoa(width))
		if screen := f.screen(); strings.ContainsAny(screen, "\u202e") {
			t.Errorf("control characters show:\n%s", screen)
		}
	}
}

func TestLargeLimitsChanges(t *testing.T) {
	s := someLimits()
	f := showLimits(t, 100, 60, s)
	f.pressControl("600 lines", 0)
	f.press("backspace", "backspace", "backspace", "9", "enter")
	if got := s.last(t, f, 1); got.Change != api.LimitsSet || got.Project || *got.Value != 9 ||
		!slices.Equal(got.Rules, []string{"lines-code"}) {
		t.Errorf("set: %+v", got)
	}
	f.pressControl("600 lines", 0)
	f.press("enter") // unchanged
	f.pressControl("600 lines", 0)
	f.press("backspace", "backspace", "backspace", "enter")
	if got := s.last(t, f, 2); *got.Value != api.LimitOff {
		t.Errorf("empty for all: %+v", got)
	}
	f.pressControl("600 lines", 0)
	f.press("x", "enter")
	if !strings.Contains(f.screen(), "Only a whole number") {
		t.Errorf("not refused:\n%s", f.screen())
	}
}

func TestLargeLimitsChangesOfTheProject(t *testing.T) {
	s := someLimits()
	f := showLimits(t, 100, 60, s)
	f.pressControl("Only shop-api", 0)
	f.pressControl("700 lines", 0)
	f.press("backspace", "backspace", "backspace", "enter")
	if got := s.last(t, f, 1); got.Change != api.LimitsReset || !got.Project {
		t.Errorf("empty for the project: %+v", got)
	}
	f.pressControl("Reset", 0)
	if got := s.last(t, f, 2); !slices.Equal(got.Rules, []string{"lines-code"}) {
		t.Errorf("reset: %+v", got)
	}
	f.pressControl("off", 0)
	if got := s.last(t, f, 3); got.Change != api.LimitsShow || *got.Show {
		t.Errorf("show: %+v", got)
	}
	f.pressControl("Add folder", 0)
	f.press("d", "enter")
	if got := s.last(t, f, 4); got.Change != api.LimitsSkipAdd || got.Folder != "d" {
		t.Errorf("folder: %+v", got)
	}
	f.pressControl("Remove", 0)
	if got := s.last(t, f, 5); got.Change != api.LimitsDisallow || got.Path != "docs/a\u202eb.md" {
		t.Errorf("remove: %+v", got)
	}
}

func TestLargeLimitsThatCannotBeRead(t *testing.T) {
	s := &limitsServer{answer: api.OverviewLimits{Problem: "limits.yaml:3: damaged"}}
	f := showLimits(t, 100, 40, s)
	f.wantScreen("cannot be changed", "limits.yaml:3: damaged")
}

func TestLargeLimitsOfAnOlderServer(t *testing.T) {
	f, _ := startSettings(t, 100, 40, "format: 1\n", proto.CapLargeLimits)
	f.model.openSettingsAt(limitsSection)
	f.send(wakeMsg{})
	f.wantScreen("Limits need a newer version of qcrew.", "Update")
}
