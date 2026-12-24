package ui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func TestReportedTitleAndAgentName(t *testing.T) {
	f := start(t, wide, 24, onePane)
	id := f.paneIDs()[0]
	f.server.Describe(api.Pane{ID: id, Status: api.StatusRunning, Title: "sh", Agent: "claude",
		Reported: &api.Reported{DisplayAgent: "reviewer\x1b[2J"}})
	f.settle()
	f.model.side.Agents = true
	if got := f.text(); !strings.Contains(got, "reviewer") {
		t.Errorf("no reported agent name:\n%s", got)
	}
}
