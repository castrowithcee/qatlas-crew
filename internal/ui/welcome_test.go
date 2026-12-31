package ui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// greeted is the screen after a start that may be the first one. claims counts how often the client asked to greet.
func greeted(t *testing.T, width, height int, first bool, list func(json.RawMessage) (any, string)) (f *fixture, claims int) {
	t.Helper()
	f, _ = startSettings(t, width, height, settingsFile)
	f.server.Answer(api.MethodIntegrationList, list)
	f.model.side.Welcome = func() bool { claims++; return first }
	f.model.resize(width, height)
	f.settle()
	f.model.resize(width, height)
	f.settle()
	return f, claims
}

func TestWelcomeShowsAgentsWithoutIntegration(t *testing.T) {
	f, claims := greeted(t, wide, 24, true, answer(integrationList()))
	f.asks(welcomeTitle)
	f.snapshot("welcome")
	if claims != 1 {
		t.Errorf("claimed %d times", claims)
	}
	if got := f.sent(api.MethodIntegrationInstall); got != nil {
		t.Errorf("installed %v", got)
	}
	f.press("enter")
	f.asks("")
	f.model.resize(wide, 20)
	f.settle()
	f.asks("")
}

func TestWelcomeOnAPhone(t *testing.T) {
	f, _ := greeted(t, 40, 30, true, answer(integrationList()))
	f.asks(welcomeTitle)
	f.snapshot("welcome_narrow")
}

func TestWelcomeWithoutAgents(t *testing.T) {
	for name, list := range map[string]func(json.RawMessage) (any, string){
		"none":   answer(api.Integrations{}),
		"failed": func(json.RawMessage) (any, string) { return nil, api.CodeInvalid },
	} {
		f, _ := greeted(t, wide, 24, true, list)
		f.asks(welcomeTitle)
		d := f.model.pop.(*dialog)
		if text := strings.Join(append(d.lines, d.buttons...), " "); strings.Contains(strings.ToLower(text), "connect") {
			t.Errorf("%s: speaks of connecting agents: %s", name, text)
		}
	}
}

func TestWelcomeLeadsToTheSettings(t *testing.T) {
	for button, section := range map[int]string{2: sectionIntegrations, 3: "Appearance"} {
		for _, way := range []string{"key", "click"} {
			f, _ := greeted(t, wide, 24, true, answer(integrationList()))
			if way == "click" {
				f.on("choice:" + string(rune('0'+button)))
				f.settle()
			} else {
				for range 4 - button { // from the right around to the left
					f.press("tab")
				}
				f.press("enter")
			}
			p := f.page()
			if got := settingsSections[p.section].name; got != section {
				t.Errorf("%s of button %d opens %s, want %s", way, button, got, section)
			}
			if section == sectionIntegrations && p.agents == nil {
				t.Error("the agents are missing")
			}
		}
	}
}

func TestNoWelcomeAfterAnotherClient(t *testing.T) {
	f, claims := greeted(t, wide, 24, false, answer(integrationList()))
	f.asks("")
	if claims != 1 {
		t.Errorf("claimed %d times", claims)
	}
}

func TestWelcomeKeepsAnOpenWindow(t *testing.T) {
	f, _ := startSettings(t, wide, 24, settingsFile)
	f.server.Answer(api.MethodIntegrationList, answer(api.Integrations{}))
	f.press("ctrl+b", "s")
	f.model.side.Welcome = func() bool { return true }
	f.model.resize(wide, 24)
	f.settle()
	f.asks(welcomeTitle)
	f.press("esc")
	f.page()
}
