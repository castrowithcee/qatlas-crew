package server

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// Every event of the catalog that is part of the event log can be waited for.
func TestEventKindsMatchTheCatalog(t *testing.T) {
	aside := []string{api.EventReset, api.EventClipboard, api.EventBell, api.EventCommandEnded, api.EventPaneGit,
		api.EventLargeFiles, api.EventLargeTold, api.EventTerminalClosed, api.EventNotification, api.EventHandover}
	var listed []string
	for _, e := range api.Events {
		if !slices.Contains(aside, e.Name) {
			listed = append(listed, e.Name)
		}
	}
	have := slices.Clone(eventKinds)
	slices.Sort(listed)
	slices.Sort(have)
	if !slices.Equal(have, listed) {
		t.Errorf("eventKinds = %v, the catalog has %v", have, listed)
	}
}
