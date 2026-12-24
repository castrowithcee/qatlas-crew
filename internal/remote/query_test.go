package remote

import "testing"

// The cases are from herdr (src/cli/machine.rs, default_label).
func TestHost(t *testing.T) {
	for target, want := range map[string]string{
		"workbox":                    "workbox",
		"dev@workbox":                "workbox",
		"ssh://workbox":              "workbox",
		"ssh://dev@workbox:2222":     "workbox",
		"ssh://dev@[::1]:2222":       "::1",
		"ssh://dev@[::1]":            "::1",
		"ssh://dev@workbox/":         "workbox",
		"ssh://dev@workbox:2222/":    "workbox",
		"user@domain@example.com":    "example.com",
		"ssh://dev@example.com:22//": "example.com",
	} {
		if got := Host(target); got != want {
			t.Errorf("Host(%q) = %q, want %q", target, got, want)
		}
	}
}
