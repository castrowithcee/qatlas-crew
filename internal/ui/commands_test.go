package ui

import (
	"encoding/json"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const popupID = state.ID("popup:c1:1")

func startCommands(t *testing.T) *fixture {
	t.Helper()
	cfg, probs := config.Parse("config.yaml", []byte(`format: 1
commands:
  - key: prefix+i
    command: run it
  - key: prefix+u
    command: htop
    type: pane
  - key: prefix+y
    command: lazygit
    type: popup
    description: Git
    width: 40
    height: 10
`))
	if len(probs) > 0 {
		t.Fatal(probs)
	}
	f := start(t, wide, 24, panes)
	f.model.side.Prompts = &Prompts{Keys: cfg.Keymap}
	f.server.Popup(popupID) // the state may describe it before it is open
	f.server.Answer(api.MethodCommandRun, clienttest.Answer(func(raw json.RawMessage) (any, string) {
		var r api.CommandRun
		if json.Unmarshal(raw, &r) != nil || r.Type != api.CommandInPopup {
			return api.CommandStarted{}, ""
		}
		return api.CommandStarted{Pane: popupID}, ""
	}))
	return f
}

func TestCommandsInTheBackgroundAndInAPane(t *testing.T) {
	f := startCommands(t)
	pane := string(f.paneIDs()[0])
	f.send(keys("ctrl+b", "i")...)
	f.want(`command.run {"pane":"` + pane + `","type":"shell","command":"run it","label":"run it"}`)
	f.send(keys("ctrl+b", "u")...)
	f.want(`command.run {"pane":"` + pane + `","type":"pane","command":"htop","label":"htop"}`)
	f.server.CommandEnded(api.Event{Code: 2, Text: "run it"})
	if screen := f.screen(); !strings.Contains(screen, "Command failed: run it") {
		t.Errorf("no report:\n%s", screen)
	}
}

func TestPopupWindow(t *testing.T) {
	f := startCommands(t)
	pane := string(f.paneIDs()[0])
	open := func() {
		f.send(keys("ctrl+b", "y")...)
		f.want(`command.run {"pane":"` + pane + `","type":"popup","command":"lazygit","label":"Git","cols":38,"rows":8}`)
		if f.model.float == nil || f.model.float.pane != popupID {
			t.Fatalf("no popup: %+v", f.model.float)
		}
	}
	open()
	if screen := f.screen(); !strings.Contains(screen, "─Git") && !strings.Contains(screen, " Git") {
		t.Errorf("no title:\n%s", screen)
	}
	// Every key goes to the popup, the prefix too.
	f.send(keys("ctrl+b")...)
	f.send(tea.PasteMsg{Content: "text"})
	got := f.requests()
	if len(got) != 2 || !strings.HasPrefix(got[0], `pane.key {"pane":"popup:c1:1"`) ||
		got[1] != `pane.paste {"pane":"popup:c1:1","text":"text"}` {
		t.Errorf("got %q", got)
	}
	// The program ends.
	f.server.CommandEnded(api.Event{Pane: popupID})
	f.settle()
	if f.model.float != nil {
		t.Fatal("the popup stayed")
	}
	// Closed with the mouse.
	open()
	at := closeBox(f.model.float.outer(f.model.width, f.model.height, false))
	f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: at.X + 1, Y: at.Y},
		tea.MouseReleaseMsg{Button: tea.MouseLeft, X: at.X + 1, Y: at.Y})
	f.want(`popup.close {"id":"popup:c1:1"}`)
	if f.model.float != nil {
		t.Error("the popup stayed")
	}
	// A smaller window shrinks it.
	open()
	f.send(tea.WindowSizeMsg{Width: 30, Height: 8})
	if got := f.requests(); !strings.Contains(strings.Join(got, "\n"), `popup.resize {"pane":"popup:c1:1","cols":28,"rows":6}`) {
		t.Errorf("got %q", got)
	}
}
