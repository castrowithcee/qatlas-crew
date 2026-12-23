package config

import (
	"strings"
	"testing"
)

func TestExpandTitle(t *testing.T) {
	value := func(name string) string { return "<" + name + ">" }
	for format, want := range map[string]string{
		"":                        "",
		"{hostname}: {workspace}": "<hostname>: <workspace>",
		"{ tab }/{pane}":          "<tab>/<pane>",
		"{terminal_title} {{a}}":  "<terminal_title> {a}",
	} {
		if got, err := ExpandTitle(format, value); err != nil || got != want {
			t.Errorf("%q gives %q, %v, want %q", format, got, err, want)
		}
	}
	for format, want := range map[string]string{
		"{hostname": "without }", "a } b": "without {", "{session}": "{session}",
	} {
		if _, err := ExpandTitle(format, value); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q gives the error %v, want one with %q", format, err, want)
		}
	}
}

func TestWindowTitleSetting(t *testing.T) {
	for line, want := range map[string]string{
		"": defaultWindowTitle, "window_title: \"\"": "", "window_title: \"{tab}\"": "{tab}",
	} {
		if cfg, probs := Parse("config.yaml", []byte("format: 1\n"+line)); cfg.WindowTitle != want || len(probs) != 0 {
			t.Errorf("%q gives %q, %v", line, cfg.WindowTitle, probs)
		}
	}
	cfg, probs := Parse("config.yaml", []byte("format: 1\nwindow_title: \"{nope}\"\n"))
	if cfg.WindowTitle != defaultWindowTitle || len(probs) != 1 || probs[0].Line != 2 || !strings.Contains(probs[0].Msg, "{nope}") {
		t.Errorf("a wrong title gives %q, %v", cfg.WindowTitle, probs)
	}
}
