package ui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// A command that is longer than the window is wide.
var installCommandLine = "curl -fsSL https://example.invalid/install.sh | " +
	strings.Repeat("env CREW_EXAMPLE=1 ", 6) + "bash"

func installList() api.AgentInstalls {
	return api.AgentInstalls{Machine: "devbox", Agents: []api.AgentInstall{
		{ID: "claude", Name: "Claude Code", Found: true, Command: "true"},
		{ID: "amp", Name: "Amp", Found: true},
		{ID: "opencode", Name: "OpenCode", Command: installCommandLine, Shell: "sh",
			Source: "https://example.invalid/docs", Guide: "https://example.invalid/docs"},
		{ID: "maki", Name: "Maki", Guide: "https://example.invalid/maki",
			Blocked: "there is no official installer for this system, see the guide"},
	}}
}

func installPage(t *testing.T, run api.AgentInstallRun) *fixture {
	t.Helper()
	f := integrationsPage(t, wide, 40)
	f.server.Answer(api.MethodAgentInstallList, answer(installList()))
	f.server.Answer(api.MethodAgentInstallRun, answer(api.AgentInstallRun{ID: "opencode", Running: true}))
	f.server.Answer(api.MethodAgentInstallRead, answer(run))
	f.section("Integrations")
	f.requests()
	return f
}

// install presses the button of the only agent that can be installed.
func (f *fixture) install() {
	f.t.Helper()
	l := f.page().layout(f.model)
	for i, c := range l.controls {
		if c.label == installAgent {
			f.page().run(f.model, i)
			f.settle()
			return
		}
	}
	f.t.Fatal("no button to install")
}

func TestInstallAsksWithTheWholeCommandAndRunsNothingWithoutAYes(t *testing.T) {
	f := installPage(t, api.AgentInstallRun{})
	f.snapshot("settings_integrations_install")
	f.install()
	f.asks("Install OpenCode?")
	d := f.model.pop.(*dialog)
	if d.lines[2] != installCommandLine {
		t.Errorf("command %q", d.lines[2])
	}
	shown := strings.ReplaceAll(strings.Join(d.layout(f.model).lines, ""), " ", "")
	if !strings.Contains(shown, strings.ReplaceAll(installCommandLine, " ", "")) {
		t.Errorf("the command is cut: %q", shown)
	}
	f.snapshot("settings_integrations_install_ask")
	f.press("esc")
	if got := f.sent(api.MethodAgentInstallRun); got != nil {
		t.Errorf("ran without a yes: %v", got)
	}
}

func TestInstallOnAnotherMachinePreselectsCancel(t *testing.T) {
	f := installPage(t, api.AgentInstallRun{})
	f.model.side.Host = "elsewhere"
	f.install()
	f.press("enter")
	if got := f.sent(api.MethodAgentInstallRun); got != nil {
		t.Errorf("ran by the default: %v", got)
	}
}

func (f *fixture) agree() {
	f.t.Helper()
	f.install()
	for range 5 { // a long text is read to its end first
		if _, ok := f.model.pop.(*dialog); !ok || f.title() != "Install OpenCode?" {
			return
		}
		f.press("enter")
	}
}

func TestInstallReportsAFailure(t *testing.T) {
	f := installPage(t, api.AgentInstallRun{ID: "opencode", Problem: "the command failed with exit code 1"})
	f.agree()
	sent := f.sent(api.MethodAgentInstallRun)
	var got api.AgentInstallConsent
	if len(sent) != 1 || json.Unmarshal([]byte(sent[0]), &got) != nil || got.Command != installCommandLine || !got.Focus {
		t.Fatalf("ran %v", sent)
	}
	toast, ok := f.model.alerts.toasts.Shown()
	if !ok || toast.Title != "Installing OpenCode failed" || toast.Body != "the command failed with exit code 1" {
		t.Errorf("toast %+v", toast)
	}
}

func TestInstallOffersTheIntegration(t *testing.T) {
	f := installPage(t, api.AgentInstallRun{ID: "opencode", Found: true, Integration: true})
	f.agree()
	f.asks("OpenCode is installed")
	f.press("left", "enter")
	f.asks("Connect OpenCode to Crew?")
}
