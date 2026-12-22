package api

// MethodConfigReload has the server read its settings file again.
const MethodConfigReload = "config.reload" // -, ConfigReloaded

// ConfigReloaded reports on the settings file. Each problem names the file and,
// where one is meant, the line. Problems quote the file and are untrusted.
type ConfigReloaded struct {
	Problems []string `json:"problems,omitempty"`
}
