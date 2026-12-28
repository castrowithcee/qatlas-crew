package api

import "testing"

func TestIntegrationStateText(t *testing.T) {
	list := Integrations{Integrations: []Integration{
		{ID: "gone", State: IntegrationNotFound},
		{ID: "left", State: IntegrationInstalled, Missing: true},
		{ID: "old", State: IntegrationOutdated},
		{ID: "free", State: IntegrationAvailable},
		{ID: "on", State: IntegrationInstalled},
	}}
	want := []struct{ id, text string }{
		{"old", "found, connection out of date"}, {"free", "found, not connected"}, {"on", "found, connected"},
		{"gone", "not found"}, {"left", "not found, connected"},
	}
	for i, got := range list.FoundFirst() {
		if got.ID != want[i].id || got.StateText() != want[i].text {
			t.Errorf("%d: %s %q, want %v", i, got.ID, got.StateText(), want[i])
		}
	}
	if list.Integrations[0].ID != "gone" {
		t.Error("the list itself was sorted")
	}
}
