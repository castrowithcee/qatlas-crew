package config

import (
	"strings"
	"testing"
)

func TestPaneSettings(t *testing.T) {
	c, probs := Parse("config.yaml", []byte("format: 1\n"))
	want := PaneSettings{Borders: BordersAuto, OuterBorders: true, Gaps: true, Scrollbars: true, AgentLabels: true}
	if len(probs) != 0 || c.Panes != want {
		t.Errorf("defaults %+v %v", c.Panes, probs)
	}
	c, probs = Parse("config.yaml", []byte("format: 1\npane_borders: always\npane_outer_borders: false\n"+
		"pane_gaps: false\npane_scrollbars: false\nshow_agent_labels_on_pane_borders: false\n"))
	if len(probs) != 0 || c.Panes != (PaneSettings{Borders: BordersAlways}) {
		t.Errorf("set %+v %v", c.Panes, probs)
	}
	for value, borders := range map[string]string{"off": BordersOff, "false": BordersOff, "true": BordersAuto} {
		c, probs = Parse("config.yaml", []byte("format: 1\npane_borders: "+value+"\n"))
		if len(probs) != 0 || c.Panes.Borders != borders {
			t.Errorf("%s: %q %v", value, c.Panes.Borders, probs)
		}
	}
}

func TestPaneProblems(t *testing.T) {
	for line, reason := range map[string]string{
		"pane_borders: none":                   `"auto", "always" or "off"`,
		"pane_outer_borders: 2":                "true or false",
		"pane_gaps: maybe":                     "true or false",
		"pane_scrollbars: []":                  "true or false",
		"show_agent_labels_on_pane_borders: x": "true or false",
	} {
		c, probs := Parse("config.yaml", []byte("format: 1\n"+line+"\n"))
		if len(probs) != 1 || probs[0].Line != 2 || !strings.Contains(probs[0].Msg, reason) {
			t.Errorf("%s: %v", line, probs)
		}
		if c.Panes != DefaultPanes() {
			t.Errorf("%s: a wrong value is in use", line)
		}
	}
}
