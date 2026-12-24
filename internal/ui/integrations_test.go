package ui

import (
	"encoding/json"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func integrationList() api.Integrations {
	agent := func(id, name, state string) api.Integration {
		return api.Integration{ID: id, Name: name, State: state, Dir: "/home/you/." + id}
	}
	return api.Integrations{Integrations: []api.Integration{
		agent("claude", "Claude Code", api.IntegrationOutdated),
		agent("codex", "Codex", api.IntegrationAvailable),
		agent("opencode", "OpenCode", api.IntegrationNotFound),
		agent("cursor", "Cursor", api.IntegrationInstalled),
	}}
}

func integrationsPage(t *testing.T, width, height int) *fixture {
	t.Helper()
	f, _ := startSettings(t, width, height, settingsFile)
	f.server.Answer(api.MethodIntegrationList, answer(integrationList()))
	f.server.Answer(api.MethodIntegrationPreview, answer(api.IntegrationFiles{Files: []api.IntegrationFile{
		{Path: "/home/you/.claude/settings.json", Action: "modify", Backup: "/home/you/.claude/backups"},
		{Path: "/home/you/.claude/hooks/qcrew-agent-state.sh", Action: "modify"},
	}}))
	if width < 64 {
		f.line("do:settings")
		f.on("settingspick")
		f.settle()
	} else {
		f.press("ctrl+b", "s")
	}
	f.section("Integrations")
	return f
}

func TestIntegrationsAskBeforeChanging(t *testing.T) {
	f := integrationsPage(t, wide, 24)
	f.snapshot("settings_integrations")
	f.requests()

	f.on("setting:0") // Update
	f.settle()
	f.asks("Update the integration for Claude Code?")
	f.snapshot("settings_integrations_ask")
	f.press("esc")
	f.page()
	if got := f.sent(api.MethodIntegrationInstall); got != nil {
		t.Errorf("installed without a yes: %v", got)
	}

	f.press("enter") // the button that has the keyboard
	f.asks("Update the integration for Claude Code?")
	f.press("enter")
	f.page()
	if got := f.sent(api.MethodIntegrationInstall); len(got) != 1 || got[0] != `{"id":"claude"}` {
		t.Errorf("installed %v", got)
	}
}

func TestIntegrationsShowWhyTheServerRefuses(t *testing.T) {
	f := integrationsPage(t, 40, 30)
	f.snapshot("settings_integrations_narrow")
	f.server.Answer(api.MethodIntegrationPreview, func(json.RawMessage) (any, string) {
		return nil, api.CodeInvalid
	})
	f.on("setting:1") // Remove of the first agent
	f.settle()
	f.page()
	if f.page().note != "refused" {
		t.Errorf("note %q", f.page().note)
	}
}

func TestIntegrationKeyboardSkipsAgentsWithoutButtons(t *testing.T) {
	f := integrationsPage(t, wide, 30)
	at := func(want int) {
		t.Helper()
		if f.page().at != want {
			t.Errorf("at %d, want %d", f.page().at, want)
		}
	}
	f.press("down")
	at(2) // Install of Codex
	f.press("down")
	at(3) // Remove of Cursor, past OpenCode
	f.press("up")
	at(2)
}
