package config

import (
	"strings"
	"testing"
)

func TestTheme(t *testing.T) {
	cfg, probs := Parse("config.yaml", []byte("format: 1\ntheme: tokyo night\n"))
	if cfg.Theme != "tokyo night" || len(probs) != 0 {
		t.Errorf("theme %q, problems %v", cfg.Theme, probs)
	}
	cfg, probs = Parse("config.yaml", []byte("format: 1\ntheme: pink\n"))
	if cfg.Theme != ThemeAuto || len(probs) != 1 || probs[0].Line != 2 || !strings.Contains(probs[0].Msg, `unknown theme "pink"`) {
		t.Errorf("theme %q, problems %v", cfg.Theme, probs)
	}
}
