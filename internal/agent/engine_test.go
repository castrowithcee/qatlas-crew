package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The tests here are the detection cases of herdr's manifest tests. Codex is
// only a registry key: each test replaces its rules with an override file in
// a temporary directory, as herdr's tests do.

func withRules(t *testing.T, rules string) *Loaded {
	t.Helper()
	return withOverrideFile(t, "id = \"codex\"\n\n"+rules)
}

func withOverrideFile(t *testing.T, content string) *Loaded {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "codex.toml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	cat, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	l, ok := cat.Lookup("codex")
	if !ok {
		t.Fatal("codex missing")
	}
	return l
}

func matchedID(ex Explain) string {
	if ex.Matched == nil {
		return ""
	}
	return ex.Matched.ID
}

func TestKnownAgentWithoutMatchIsIdle(t *testing.T) {
	l := withRules(t, "[[rules]]\nid = \"test\"\nstate = \"working\"\ncontains = [\"active-marker\"]\n")
	ex := l.Explain(Input{Screen: "unmatched-marker"})
	if ex.State != Idle || ex.VisibleIdle || ex.FallbackReason != fallbackKnownAgentIdle || ex.Matched != nil {
		t.Errorf("got %+v", ex)
	}
	if ex.Source.Kind != "override" || ex.Warning != "" {
		t.Errorf("source %+v warning %q", ex.Source, ex.Warning)
	}
}

func TestRuleSemanticsApplyGatesPriorityAndLineRegex(t *testing.T) {
	l := withRules(t, `
[[rules]]
id = "low_contains"
state = "idle"
priority = 1
contains = ["match"]

[[rules]]
id = "high_nested_gates"
state = "working"
priority = 10
contains = ["match"]
all = [
  { any = [{ regex = ["w[io]n"] }, { contains = ["fallback"] }] },
]
not = [
  { contains = ["blocked"] },
]

[[rules]]
id = "line_regex"
state = "blocked"
priority = 20
line_regex = ["^exact line$"]
`)
	for _, tc := range []struct {
		screen string
		state  State
		rule   string
	}{
		{"match win", Working, "high_nested_gates"},
		{"MATCH Fallback", Working, "high_nested_gates"}, // contains ignores case
		{"match win blocked", Idle, "low_contains"},
		{"before\nexact line\nafter", Blocked, "line_regex"},
		{"before\nexact line\r\nafter", Blocked, "line_regex"},
		{"not exact line here", Idle, ""},
	} {
		ex := l.Explain(Input{Screen: tc.screen})
		if ex.State != tc.state || matchedID(ex) != tc.rule {
			t.Errorf("%q: state %s rule %q, want %s %q", tc.screen, ex.State, matchedID(ex), tc.state, tc.rule)
		}
	}
}

func TestEqualPriorityTakesTheEarlierRule(t *testing.T) {
	l := withRules(t, "[[rules]]\nid = \"a\"\nstate = \"working\"\ncontains = [\"x\"]\n[[rules]]\nid = \"b\"\nstate = \"blocked\"\ncontains = [\"x\"]\n")
	if ex := l.Explain(Input{Screen: "x"}); matchedID(ex) != "a" || len(ex.Evaluated) != 2 || !ex.Evaluated[1].Matched {
		t.Errorf("got %+v", ex)
	}
}

func TestEndAnchoredFooterGatesAllowOnlyAuxiliaryTail(t *testing.T) {
	l := withRules(t, `
[[rules]]
id = "live_controls"
state = "blocked"
region = "whole_recent"
regex = ['(?i)(?:^|\n)controls:\s+(?:confirm-marker|select-marker\s+navigate-marker)\s+cancel-marker[ \t]*\n---[^\n]*(?:\npanel: \d+(?:\nrow: [^\n]+)+(?:\n… \+\d+ pending)?)?(?:\n[ \t]*)*\z']
`)
	state := func(screen string) State { return l.Explain(Input{Screen: screen}).State }
	footer := "controls: select-marker navigate-marker cancel-marker"
	later := []string{"new output", "prompt:", "--- next\nprompt:", "prompt: continue…", "working: processing…", "…ordinary output", "finished…", "… +2 arbitrary words"}
	for _, tail := range []string{
		"--- name",
		"--- name\npanel: 5\nrow: active\nrow: pending\nrow: pending\nrow: pending\nrow: done\n",
		"--- name\npanel: 5\nrow: active\nrow: done\n… +3 pending",
	} {
		live := "old output\n" + footer + "\n" + tail
		if state(live) != Blocked {
			t.Errorf("live footer not blocked: %q", live)
		}
		for _, l := range later {
			if state(live+"\n"+l) != Idle {
				t.Errorf("historic footer blocked: %q", live+"\n"+l)
			}
		}
	}
	for _, tail := range []string{"--- name\n… +2 pending", "--- name\nrow: active", "--- name\npanel: 5",
		"--- name\npanel: 5\nrow: active\n  working: processing…", "--- name\npanel: 5\nrow: active\n  prompt: continue…"} {
		if state(footer+"\n"+tail) != Idle {
			t.Errorf("auxiliary tail accepted: %q", tail)
		}
	}
	for _, c := range []string{"controls: confirm-marker cancel-marker", "controls: select-marker\nnavigate-marker cancel-marker", "controls:\nselect-marker\nnavigate-marker\ncancel-marker"} {
		if state(c+"\n--- name") != Blocked {
			t.Errorf("controls not blocked: %q", c)
		}
	}
	for _, c := range []string{"controls: select-marker cancel-marker", "controls: navigate-marker cancel-marker", "controls: confirm-marker",
		"controls: select-marker unrelated navigate-marker cancel-marker", "controls: select-marker\nprompt: navigate-marker cancel-marker"} {
		if state("confirm-marker navigate-marker\n"+c+"\n--- name") != Idle {
			t.Errorf("wrong controls blocked: %q", c)
		}
	}
}

func TestPairedAlternativesRequireCompleteGatesAtBottomBuffer(t *testing.T) {
	l := withRules(t, `
[[rules]]
id = "paired"
state = "blocked"
region = "bottom_non_empty_lines(3)"
visible_blocker = true
any = [
  { all = [
    { contains = ["alpha heading"] },
    { regex = ['alpha\s+control\s*\z'] },
  ] },
  { all = [
    { contains = ["beta heading"] },
    { regex = ['beta\s+control\s*\z'] },
  ] },
]
`)
	for _, text := range []string{"alpha heading\nalpha control", "beta heading\nbeta\ncontrol"} {
		if ex := l.Explain(Input{Screen: text}); ex.State != Blocked || !ex.VisibleBlocker {
			t.Errorf("%q: %+v", text, ex)
		}
	}
	for _, text := range []string{"alpha heading\nbeta control", "beta heading\nalpha control", "beta control", "beta heading",
		"beta heading\nbeta control\nnewer content", "beta heading\nfiller one\nfiller two\nbeta control"} {
		if ex := l.Explain(Input{Screen: text}); ex.Matched != nil || ex.VisibleBlocker {
			t.Errorf("%q matched: %+v", text, ex)
		}
	}
}

func TestOSCRegionsUseSeparateInputsAndSharePriority(t *testing.T) {
	l := withRules(t, `
[[rules]]
id = "screen"
state = "idle"
priority = 10
visible_idle = true
contains = ["screen-marker"]

[[rules]]
id = "title"
state = "working"
priority = 20
region = "osc_title"
visible_working = true
regex = ['^title-marker$']

[[rules]]
id = "progress"
state = "blocked"
priority = 30
region = "osc_progress"
visible_blocker = true
regex = ['^progress-marker$']
`)
	for _, tc := range []struct {
		screen, title, progress string
		state                   State
		rule                    string
	}{
		{"screen-marker", "", "", Idle, "screen"},
		{"screen-marker", "title-marker", "", Working, "title"},
		{"screen-marker", "title-marker", "progress-marker", Blocked, "progress"},
		{"screen-marker title-marker progress-marker", "", "", Idle, "screen"},
	} {
		ex := l.Explain(Input{Screen: tc.screen, OSCTitle: tc.title, OSCProgress: tc.progress})
		if ex.State != tc.state || matchedID(ex) != tc.rule ||
			ex.VisibleIdle != (tc.state == Idle) || ex.VisibleWorking != (tc.state == Working) || ex.VisibleBlocker != (tc.state == Blocked) {
			t.Errorf("%+v: got %+v", tc, ex)
		}
	}
	if ex := l.Explain(Input{OSCTitle: "progress-marker", OSCProgress: "title-marker"}); ex.Matched != nil {
		t.Errorf("swapped inputs matched: %+v", ex)
	}
}

func TestSkipRuleSuppressesStateUpdate(t *testing.T) {
	l := withRules(t, `
[[rules]]
id = "activity"
state = "working"
priority = 10
visible_working = true
contains = ["activity-marker"]

[[rules]]
id = "overlay"
state = "unknown"
priority = 20
skip_state_update = true
contains = ["overlay-marker"]
`)
	ex := l.Explain(Input{Screen: "activity-marker overlay-marker"})
	if ex.State != Unknown || !ex.SkipStateUpdate || ex.SkippedUpdateReason != "matched_rule:overlay" ||
		ex.VisibleIdle || ex.VisibleWorking || ex.VisibleBlocker {
		t.Errorf("got %+v", ex)
	}
}

func TestVisibleFlagsOnlyCountForTheirOwnState(t *testing.T) {
	l := withRules(t, "[[rules]]\nid = \"a\"\nstate = \"idle\"\nvisible_working = true\nvisible_blocker = true\ncontains = [\"x\"]\n")
	if ex := l.Explain(Input{Screen: "x"}); ex.VisibleWorking || ex.VisibleBlocker {
		t.Errorf("got %+v", ex)
	}
}

func TestOverrideProblemsFallBackToBundledWithWarning(t *testing.T) {
	for name, content := range map[string]string{
		"syntax":     "id = ",
		"unknown":    "id = \"codex\"\nbogus = 1\n[[rules]]\nid = \"a\"\ncontains = [\"x\"]\n",
		"other id":   "id = \"claude\"\n[[rules]]\nid = \"a\"\ncontains = [\"x\"]\n",
		"empty file": "",
	} {
		l := withOverrideFile(t, content)
		if l.Source.Kind != "bundled" || !strings.Contains(l.Warning, "ignored override") {
			t.Errorf("%s: source %+v warning %q", name, l.Source, l.Warning)
		}
	}
}

func TestOverrideMatchesByAliasAndKeepsBundledNames(t *testing.T) {
	dir := t.TempDir()
	content := "id = \"claude-code\"\n[[rules]]\nid = \"mine\"\nstate = \"blocked\"\ncontains = [\"stop\"]\n"
	if err := os.WriteFile(filepath.Join(dir, "claude.toml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	cat, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	l, _ := cat.Lookup("claude-code")
	if ex := l.Explain(Input{Screen: "STOP"}); ex.State != Blocked || ex.Agent != "claude" || ex.Source.Kind != "override" {
		t.Errorf("got %+v", ex)
	}
}
