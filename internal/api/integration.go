package api

import "slices"

// The methods of integrations work on the machine of the server, where the
// agents are.
const (
	MethodIntegrationList    = "integration.list"    // -, Integrations
	MethodIntegrationPreview = "integration.preview" // IntegrationPlan, IntegrationFiles
	MethodIntegrationInstall = "integration.install" // IntegrationRef, IntegrationFiles
	MethodIntegrationRemove  = "integration.remove"  // IntegrationRef, IntegrationFiles
)

// States of an integration.
const (
	IntegrationInstalled = "installed"
	IntegrationOutdated  = "outdated"
	IntegrationAvailable = "available" // the agent is there, the integration is not
	IntegrationNotFound  = "not found"
)

// StateText says for people whether the agent is on the machine, and whether Crew is connected with it.
func (i Integration) StateText() string {
	found := "found"
	if !i.Found() {
		found = "not found"
	}
	switch i.State {
	case IntegrationInstalled:
		return found + ", connected"
	case IntegrationOutdated:
		return found + ", connection out of date"
	case IntegrationAvailable:
		return found + ", not connected"
	}
	return found
}

// Found reports whether the agent is on the machine. An older server does not say when only its integration is left.
func (i Integration) Found() bool { return i.State != IntegrationNotFound && !i.Missing }

// FoundFirst are the integrations with the agents that are on the machine first.
func (l Integrations) FoundFirst() []Integration {
	rank := func(i Integration) int {
		if i.Found() {
			return 0
		}
		return 1
	}
	out := slices.Clone(l.Integrations)
	slices.SortStableFunc(out, func(a, b Integration) int { return rank(a) - rank(b) })
	return out
}

// Integrations are all integrations qcrew knows.
type Integrations struct {
	Integrations []Integration `json:"integrations"`
}

// Integration is an integration and how it stands.
type Integration struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	State   string `json:"state"`
	Dir     string `json:"dir,omitempty"`
	Problem string `json:"problem,omitempty"`
	Missing bool   `json:"missing,omitempty"` // the agent is not on the machine, whatever the state
}

// IntegrationRef names an integration.
type IntegrationRef struct {
	ID string `json:"id"`
}

// IntegrationPlan asks for what a change would do.
type IntegrationPlan struct {
	ID     string `json:"id"`
	Remove bool   `json:"remove,omitempty"`
}

// IntegrationFiles are the files a change touches.
type IntegrationFiles struct {
	Files []IntegrationFile `json:"files"`
}

// IntegrationFile is one file of a change.
type IntegrationFile struct {
	Path   string `json:"path"`
	Action string `json:"action"`
	Backup string `json:"backup,omitempty"`
}
