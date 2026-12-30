package server

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

func TestPasteOnlyWhereAShellWaits(t *testing.T) {
	_, _, c, term, pane := onePane(t)
	paste := api.PanePaste{Pane: pane, Text: "make", NeedBracketed: true, NeedPrompt: true}
	for name, job := range map[string][]pty.Process{
		"program":      {{Name: "vim", Args: []string{"vim"}}},
		"agent":        {claudeProgram},
		"shell script": {{Name: "sh", Args: []string{"sh", "build.sh"}, Own: true}},
		"inner shell":  {{Name: "bash", Args: []string{"bash"}}},
		"with a child": {shellProgram, {Name: "sleep", Args: []string{"sleep", "9"}}},
		"unknown":      nil,
	} {
		term.front(job...)
		term.taken()
		c.wantCode(api.CodeInvalid, api.MethodPanePaste, paste)
		if got := term.taken(); got != "" {
			t.Errorf("%s got %q", name, got)
		}
	}
	term.front(shellProgram)
	c.sends(term, "make", api.MethodPanePaste, paste)
	lines := api.PanePaste{Pane: pane, Text: "one\ntwo", NeedBracketed: true, NeedPrompt: true}
	c.wantCode(api.CodeInvalid, api.MethodPanePaste, lines) // the shell takes no blocks
}
