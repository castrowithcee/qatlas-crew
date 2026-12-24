package api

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

// IntegrationStateText words a state for people.
func IntegrationStateText(state string) string {
	switch state {
	case IntegrationOutdated:
		return "older version"
	case IntegrationAvailable:
		return "not installed"
	}
	return state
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
