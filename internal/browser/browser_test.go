package browser

import (
	"strings"
	"testing"
)

func TestValid(t *testing.T) {
	for _, raw := range []string{"https://example.invalid/a?b=c&d=%20#e", "http://127.0.0.1:8080/", "https://example.invalid/ü"} {
		if !Valid(raw) {
			t.Errorf("%q is refused", raw)
		}
	}
	for _, raw := range []string{
		"", "-h", "--help", "file:///etc/passwd", "javascript:alert(1)", "HTTPS://example.invalid", "https://",
		"https:example.invalid", " https://example.invalid", "https://example.invalid/a b",
		"https://example.invalid/\x1b]52", "https://example.invalid/\n", "https://example.invalid/\u202e",
		"https://example.invalid/" + strings.Repeat("a", maxURL),
	} {
		if Valid(raw) {
			t.Errorf("%q is allowed", raw)
		}
	}
}

func TestReachable(t *testing.T) {
	tests := []struct {
		goos, env string
		want      bool
	}{
		{"linux", "", false},
		{"linux", "DISPLAY", true},
		{"linux", "WAYLAND_DISPLAY", true},
		{"linux", "SSH_TTY", false},
		{"linux", "SSH_TTY DISPLAY", true},
		{"darwin", "", true},
		{"darwin", "SSH_CONNECTION", false},
		{"windows", "", true},
		{"windows", "SSH_CONNECTION", false},
	}
	for _, tt := range tests {
		set := " " + tt.env + " "
		env := func(name string) string {
			if strings.Contains(set, " "+name+" ") {
				return "x"
			}
			return ""
		}
		if got := reachable(tt.goos, env); got != tt.want {
			t.Errorf("reachable(%s, %q) = %t", tt.goos, tt.env, got)
		}
	}
}
