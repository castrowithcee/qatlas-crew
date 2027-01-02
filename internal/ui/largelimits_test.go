package ui

import (
	"encoding/json"
	"path/filepath"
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
		shown := strings.TrimSpace(c.label + " " + c.unit)
		labels = append(labels, shown)
		if shown == label {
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

func TestLargeLimitsTell(t *testing.T) {
	s := someLimits()
	f := showLimits(t, 100, 60, s)
	f.pressControl("○ off", 0)
	if got := s.last(t, f, 1); got.Change != api.LimitsTell || got.Project || !*got.Tell {
		t.Errorf("on for all: %+v", got)
	}
	s.set(func(a *api.OverviewLimits) { a.Tell = true })
	f.readAgain()
	f.pressControl("● on", 1)
	if got := s.last(t, f, 2); *got.Tell {
		t.Errorf("off for all: %+v", got)
	}
	f.pressControl("Only shop-api", 0)
	f.pressControl("off", 1)
	if got := s.last(t, f, 3); got.Change != api.LimitsTell || !got.Project || *got.Tell {
		t.Errorf("off in the project: %+v", got)
	}
	f.pressControl("on", 1)
	if got := s.last(t, f, 4); !got.Project || !*got.Tell {
		t.Errorf("on in the project: %+v", got)
	}
	f.pressControl("as all: on", 1)
	if got := s.last(t, f, 5); got.Tell != nil {
		t.Errorf("as all: %+v", got)
	}
}

func TestLargeLimitsTellOfAnOlderServer(t *testing.T) {
	f, _ := startSettings(t, 100, 60, "format: 1\n", proto.CapLargeTell)
	f.server.Answer(api.MethodOverviewLimits, someLimits().read)
	f.model.openSettingsAt(limitsSection)
	f.send(wakeMsg{})
	f.wantScreen("Tell the agent by itself", "Needs a newer version of qcrew.", "Update")
	f.pressControl("Update", 0)
	f.wantScreen("Update needed", "Telling an agent about large files needs")
}

func TestSettingsSearchFindsTell(t *testing.T) {
	s := someLimits()
	f := showLimits(t, 100, 60, s)
	p := f.model.pop.(*settingsPage)
	for _, query := range []string{"tell", "agent"} {
		p.query = newRenaming(query)
		p.search(f.model)
		if !p.hits["Large files"] {
			t.Errorf("%q: %v", query, p.hits)
		}
	}
}

func (s *limitsServer) set(change func(*api.OverviewLimits)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change(&s.answer)
}

// readAgain lets the time pass after which the open section reads the limits again.
func (f *fixture) readAgain() {
	f.t.Helper()
	f.send(limitsDue{})
	f.settle()
}

func TestLargeLimitsReadAgain(t *testing.T) {
	for _, project := range []string{"/work/shop-api", ""} {
		s := someLimits()
		s.answer.Project = project
		f := showLimits(t, 100, 60, s)
		s.set(func(a *api.OverviewLimits) { a.Rules[0].All = new(123) })
		f.readAgain()
		f.wantScreen("123")
		was := s.answer
		s.set(func(a *api.OverviewLimits) {
			*a = api.OverviewLimits{Project: project, Problem: "limits.yaml: damaged"}
		})
		f.readAgain()
		f.wantScreen("cannot be changed", "limits.yaml: damaged")
		s.set(func(a *api.OverviewLimits) { *a = was })
		f.readAgain()
		f.wantScreen("123")

		f.server.Answer(api.MethodOverviewLimits, func(json.RawMessage) (any, string) { return "gone away", "internal" })
		f.readAgain()
		f.wantScreen("could not be read again", "gone away", "123")
		f.server.Answer(api.MethodOverviewLimits, s.read)
		f.readAgain()
		if strings.Contains(f.screen(), "could not be read again") {
			t.Errorf("the error stays:\n%s", f.screen())
		}
	}
}

func TestLargeLimitsReadLeavesTheInput(t *testing.T) {
	s := someLimits()
	f := showLimits(t, 100, 60, s)
	s.set(func(a *api.OverviewLimits) { a.Problem, a.Rules = "limits.yaml: damaged", nil })
	f.send(limitsDue{}) // its answer arrives while the value is typed
	f.pressControl("600 lines", 0)
	f.press("7")
	f.settle()
	f.readAgain()
	p := f.model.pop.(*settingsPage)
	if p.input.String() != "6007" || p.editing == "" || strings.Contains(f.screen(), "damaged") {
		t.Fatalf("%q %q:\n%s", p.input.String(), p.editing, f.screen())
	}
	f.press("esc")
	f.readAgain()
	f.wantScreen("damaged")
}

func TestLargeLimitsTypedNumbers(t *testing.T) {
	s := someLimits()
	f := showLimits(t, 100, 60, s)
	changes := 0
	for typed, want := range map[string]int{
		"15": 15, "20,000": 20000, "1,234,567": 1234567, "0": api.LimitOff, "2147483647": 2147483647,
		"1.5": -2, "1,5": -2, "2,00": -2, "20000,000": -2, ",5": -2, "1 000": -2, "-1": -2, "+1": -2, "x": -2,
		"2147483648": -2, "99999999999999999999": -2,
	} {
		p := f.model.pop.(*settingsPage)
		p.editing, p.note, p.large.start = largeLimitsKey+"lines-code", "", "600"
		p.input = newRenaming(typed)
		p.commit(f.model)
		f.send(wakeMsg{})
		f.settle()
		if want == -2 {
			if p.note != "Only a whole number" {
				t.Errorf("%q is accepted", typed)
			}
		} else {
			changes++
		}
		s.mu.Lock()
		got := slices.Clone(s.changes)
		s.mu.Unlock()
		if len(got) != changes || want != -2 && *got[changes-1].Value != want {
			t.Errorf("%q: %d changes, want %d with %d", typed, len(got), changes, want)
			changes = len(got)
		}
	}
}

func TestLargeLimitsOfAnotherMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		here, there := someLimits(), someLimits()
		for target, s := range map[string]*limitsServer{"": here, "one": there} {
			f.servers[target].Answer(api.MethodOverviewLimits, s.read)
			f.servers[target].Answer(api.MethodOverviewSetLimits, s.write)
		}
		f.model.side.ConfigFile = filepath.Join(t.TempDir(), "config.yaml")
		f.goTo("one")
		f.send(does(func(m *Model) { m.openSettingsAt(limitsSection) }))
		f.settle()
		f.pressControl("● on", 0)
		f.settle()
		if len(there.changes) != 1 || len(here.changes) != 0 {
			t.Errorf("changes there %d, here %d", len(there.changes), len(here.changes))
		}
	})
}
