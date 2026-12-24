package testutil

import "testing"

// NoGitMaintenance keeps git from tidying up a repository after a command has
// ended, where a test may already be copying or removing it.
func NoGitMaintenance(t testing.TB) {
	t.Helper()
	for name, value := range map[string]string{
		"GIT_CONFIG_COUNT": "2",
		"GIT_CONFIG_KEY_0": "maintenance.auto", "GIT_CONFIG_VALUE_0": "false",
		"GIT_CONFIG_KEY_1": "gc.auto", "GIT_CONFIG_VALUE_1": "0",
	} {
		t.Setenv(name, value)
	}
}
