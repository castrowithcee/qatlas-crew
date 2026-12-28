package integration

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGuardDoubtsOfFurtherAgents(t *testing.T) {
	for _, c := range []struct {
		id, goos, file, content, want string
		unsure                        bool
	}{
		{"copilot", runtime.GOOS, "settings.json", `{"disableAllHooks": true}`, "switched off", true},
		{"cursor", runtime.GOOS, "", "", "cannot tell", true},
		{"grok", "windows", "", "", "cannot tell", true},
		{"grok", "linux", "", "", "", false},
		{"gemini", runtime.GOOS, "settings.json", `{"hooksConfig": {"enabled": false}}`, "switched off", false},
		{"gemini", runtime.GOOS, "settings.json", `{"hooksConfig": {"disabled": ["qcrew-sentinel"]}}`,
			"switched off", false},
		{"gemini", runtime.GOOS, "settings.json", `{"hooksConfig": {"disabled": ["other"]}}`, "", false},
	} {
		e, dir := agentDir(t, c.goos, c.id)
		if c.file != "" {
			write(t, filepath.Join(dir, c.file), c.content)
		}
		must(t)(SetGuards(e, testGuard, false))
		s := guardStatus(t, e, c.id)
		if s.State != GuardPresent || s.Problem != "" || (c.want == "") != (s.Doubt == "") ||
			!strings.Contains(s.Doubt, c.want) || s.Unsure != c.unsure {
			t.Errorf("%s %q: %+v", c.id, c.content, s)
		}
	}
}

// The folder of Gemini is also that of Antigravity, which alone says nothing.
func TestGeminiNeedsMoreThanItsFolder(t *testing.T) {
	e, _ := agentDir(t, runtime.GOOS, "gemini")
	if s := guardStatus(t, e, "gemini"); s.Found || s.HasDir {
		t.Errorf("status %+v", s)
	}
	if done := must(t)(SetGuards(e, testGuard, false)); len(done) != 0 {
		t.Errorf("changed %v", done)
	}
}
