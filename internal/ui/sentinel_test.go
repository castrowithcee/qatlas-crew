package ui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func sentinelState(on bool) api.Sentinel {
	claude := api.SentinelAgent{ID: "claude", Name: "Claude Code", Found: true, Hook: "missing", Reason: "Sentinel is off"}
	if on {
		claude.Protected, claude.Hook, claude.Reason = true, "installed", ""
	}
	return api.Sentinel{Enabled: on, Node: api.SentinelNode{Path: "/usr/bin/node", Version: "v22.23.2"},
		Agents: []api.SentinelAgent{claude}}
}

func sentinelFiles(files ...api.IntegrationFile) api.IntegrationFiles {
	return api.IntegrationFiles{Files: append([]api.IntegrationFile{}, files...)}
}

var sentinelFile = api.IntegrationFile{Path: "/home/you/.claude/settings.json", Action: "modify",
	Backup: "/home/you/.claude/backups"}

func sentinelPage(t *testing.T, width, height int, state api.Sentinel) *fixture {
	t.Helper()
	f, _ := startSettings(t, width, height, settingsFile)
	f.server.Answer(api.MethodIntegrationList, answer(integrationList()))
	f.server.Answer(api.MethodSentinelStatus, answer(state))
	f.server.Answer(api.MethodSentinelPreview, answer(sentinelFiles(sentinelFile)))
	f.server.Answer(api.MethodSentinelEnable, answer(sentinelFiles(sentinelFile)))
	f.server.Answer(api.MethodSentinelDisable, answer(sentinelFiles(sentinelFile)))
	if width < 64 {
		f.line("do:settings")
		f.on("settingspick")
		f.settle()
	} else {
		f.press("ctrl+b", "s")
	}
	f.section(sectionSentinel)
	return f
}

// called counts the requests of a method without parameters.
func (f *fixture) called(method string) (n int) {
	for _, r := range f.requests() {
		if r == method {
			n++
		}
	}
	return n
}

func TestSentinelAsksBeforeSwitchingOn(t *testing.T) {
	f := sentinelPage(t, wide, 30, sentinelState(false))
	f.snapshot("settings_sentinel_off")
	f.requests()

	f.press("enter")
	f.asks("Protect agents on this machine?")
	f.snapshot("settings_sentinel_ask")
	f.press("esc")
	if got := f.called(api.MethodSentinelEnable); got != 0 {
		t.Errorf("switched on without a yes: %v", got)
	}
	f.on("setting:0")
	f.settle()
	f.server.Answer(api.MethodSentinelStatus, answer(sentinelState(true)))
	f.press("enter")
	f.snapshot("settings_sentinel_on")
	if got := f.called(api.MethodSentinelEnable); got != 1 {
		t.Errorf("enabled %v", got)
	}
}

// The other agents say what Crew cannot tell and where their hook has a gap.
func TestSentinelAgentsWithNotes(t *testing.T) {
	state := sentinelState(true)
	state.Agents = append(state.Agents,
		api.SentinelAgent{ID: "codex", Name: "Codex", Found: true, Hook: "installed", Unknown: true,
			Reason: "Crew cannot tell whether Codex trusts the current hook, check /hooks in Codex",
			Note:   "Codex runs a new or changed hook only after you trust it: open /hooks in Codex."},
		api.SentinelAgent{ID: "kimi", Name: "Kimi Code", Found: true, Protected: true, Hook: "installed",
			Note: "Kimi Code runs the call anyway if the hook crashes or times out, and has no switch against that."})
	sentinelPage(t, wide, 30, state).snapshot("settings_sentinel_agents")
}

func TestSentinelSwitchesOff(t *testing.T) {
	f := sentinelPage(t, wide, 30, sentinelState(true))
	f.requests()
	f.press("enter")
	f.asks("Stop protecting agents on this machine?")
	f.press("esc")
	if got := f.called(api.MethodSentinelDisable); got != 0 {
		t.Errorf("switched off without a yes: %v", got)
	}

	// Without a file to change there is nothing to ask; after an error the state is read again.
	f.server.Answer(api.MethodSentinelPreview, answer(sentinelFiles()))
	f.server.Answer(api.MethodSentinelDisable, func(json.RawMessage) (any, string) { return nil, api.CodeInvalid })
	f.press("enter")
	got := strings.Join(f.requests(), "\n")
	if !strings.Contains(got, api.MethodSentinelDisable) || !strings.Contains(got, api.MethodSentinelStatus) {
		t.Errorf("requests %s", got)
	}
	if f.page().note != "refused" {
		t.Errorf("note %q", f.page().note)
	}
}

func TestSentinelWithoutNode(t *testing.T) {
	state := sentinelState(false)
	state.Node = api.SentinelNode{Problem: "Node.js was not found in PATH"}
	f := sentinelPage(t, wide, 30, state)
	f.snapshot("settings_sentinel_no_node")
	f.server.Answer(api.MethodSentinelPreview, func(json.RawMessage) (any, string) { return nil, api.CodeInvalid })
	f.requests()
	f.press("enter")
	f.page() // no dialog
	if f.page().note != "refused" || f.called(api.MethodSentinelEnable) != 0 {
		t.Errorf("note %q", f.page().note)
	}
}

func TestSentinelRenewsTheHook(t *testing.T) {
	state := sentinelState(true)
	state.Agents[0].Protected, state.Agents[0].Hook = false, "outdated"
	state.Agents[0].Reason = "the hook is out of date"
	f := sentinelPage(t, wide, 30, state)
	f.requests()
	f.on("setting:1")
	if got := f.called(api.MethodSentinelEnable); got != 1 {
		t.Errorf("enabled %v", got)
	}
}

func TestSentinelUnreadableSwitch(t *testing.T) {
	state := sentinelState(false)
	state.Problem = "state.json is broken"
	f := sentinelPage(t, wide, 30, state)
	f.requests()
	f.press("enter")
	f.asks("Stop protecting agents on this machine?")
	f.press("enter")
	if got := f.called(api.MethodSentinelDisable); got != 1 {
		t.Errorf("disabled %v", got)
	}
}

func TestSentinelNarrow(t *testing.T) {
	sentinelPage(t, 40, 40, sentinelState(true)).snapshot("settings_sentinel_narrow")
}

func TestSentinelOlderServer(t *testing.T) {
	f, _ := startSettings(t, wide, 30, settingsFile)
	f.server.Refuse(api.MethodSentinelStatus, api.CodeUnknownMethod)
	f.press("ctrl+b", "s")
	f.section(sectionSentinel)
	f.asks(outdatedTitle)
}

func TestSentinelDownloadsNode(t *testing.T) {
	missing := sentinelState(false)
	missing.Node = api.SentinelNode{Problem: "Node.js was not found in PATH", Release: &api.SentinelRelease{
		Version: "26.15.1", URL: "https://nodejs.org/dist/v26.15.1/node.tar.gz", Size: 63_387_939,
		Dir: "~/.qatlas/crew/tools"}}
	f := sentinelPage(t, wide, 30, missing)
	f.snapshot("settings_sentinel_download")
	running := api.SentinelDownload{Running: true, Done: 1_000_000, Total: 63_387_939}
	f.server.Answer(api.MethodSentinelNodeDownload, answer(running))
	f.server.Answer(api.MethodSentinelNodeRead, answer(api.SentinelDownload{}))
	f.requests()

	f.press("enter") // Protect agents leads to the same question
	f.asks("Download Node 26.15.1?")
	f.snapshot("settings_sentinel_download_ask")
	f.press("esc")
	if got := f.called(api.MethodSentinelNodeDownload); got != 0 {
		t.Errorf("downloaded without a yes: %v", got)
	}
	// On another machine Cancel is chosen at first.
	f.model.side.Host = "example.com"
	f.on("setting:1")
	f.press("enter")
	if got := f.called(api.MethodSentinelNodeDownload); got != 0 {
		t.Errorf("another machine: %v", got)
	}
	f.model.side.Host = ""
	f.on("setting:0")
	f.settle()
	f.server.Answer(api.MethodSentinelStatus, answer(sentinelState(false)))
	f.press("enter")
	f.asks("Protect agents on this machine?") // and on to the hooks
}

func TestSentinelShowsTheDownload(t *testing.T) {
	state := sentinelState(false)
	state.Node = api.SentinelNode{Problem: "Node.js was not found in PATH",
		Release:  &api.SentinelRelease{Version: "26.15.1", Size: 63_387_939},
		Download: &api.SentinelDownload{Done: 1, Total: -1, Problem: "Node.js could not be downloaded"}}
	f := sentinelPage(t, wide, 30, state)
	f.snapshot("settings_sentinel_download_failed")
}

func TestSentinelRules(t *testing.T) {
	state := sentinelState(true)
	state.Rules = api.SentinelRules{Hint: "Run tests in CI.",
		Tests: api.SentinelRulebook{Name: "crew-tests-elsewhere", Path: "/home/you/rules/crew-tests-elsewhere/rulebook.json"},
		Own: []api.SentinelRulebook{
			{Name: "rake", Path: "/home/you/rules/rake/rulebook.json", On: true},
			{Name: "broken", Path: "/home/you/rules/broken/rulebook.json", Problem: "Invalid JSON"},
		}}
	f := sentinelPage(t, wide, 56, state)
	f.server.Answer(api.MethodSentinelRule, answer(api.SentinelRulebook{}))
	f.server.Answer(api.MethodSentinelCopy, answer(api.SentinelRulebook{Path: "/home/you/rules/tests-elsewhere/rulebook.json"}))
	f.requests()

	f.press("down", "enter") // the switch of the tests follows that of Sentinel
	if got := f.called(api.MethodSentinelStatus); got != 1 {
		t.Errorf("read again %d times", got)
	}
	f.press("down", "down", "down", "down") // to the last rulebook, which scrolls the rows into view
	f.snapshot("settings_sentinel_rules")
}
