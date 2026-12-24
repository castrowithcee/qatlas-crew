package config

import (
	"slices"
	"strings"
	"testing"
)

func TestMouseSettings(t *testing.T) {
	c, probs := Parse("config.yaml", []byte("format: 1\n"))
	want := Mouse{Capture: true, CopyOnSelect: true, ScrollLines: 3}
	if len(probs) != 0 || c.Mouse != want || c.Mouse.Passthrough() != nil {
		t.Errorf("defaults %+v %v", c.Mouse, probs)
	}
	c, probs = Parse("config.yaml", []byte("format: 1\nmouse_capture: false\ncopy_on_select: false\n"+
		"mouse_scroll_lines: 1\nright_click_passthrough_modifier: Control + option\n"))
	if len(probs) != 0 || c.Mouse.Capture || c.Mouse.CopyOnSelect || c.Mouse.ScrollLines != 1 ||
		!slices.Equal(c.Mouse.Passthrough(), []string{"ctrl", "alt"}) {
		t.Errorf("set %+v %v", c.Mouse, probs)
	}
	for _, off := range []string{`""`, "off", "none", "disabled"} {
		c, probs = Parse("config.yaml", []byte("format: 1\nright_click_passthrough_modifier: "+off+"\n"))
		if len(probs) != 0 || c.Mouse.Passthrough() != nil {
			t.Errorf("%s: %v %v", off, c.Mouse.Passthrough(), probs)
		}
	}
}

func TestMouseProblems(t *testing.T) {
	for line, reason := range map[string]string{
		"mouse_capture: maybe":                    "true or false",
		"copy_on_select: 2":                       "true or false",
		"mouse_scroll_lines: 0":                   "from 1 to 65535",
		"right_click_passthrough_modifier: shift": "without shift",
		"right_click_passthrough_modifier: ctrl+": "without shift",
	} {
		c, probs := Parse("config.yaml", []byte("format: 1\n"+line+"\n"))
		if len(probs) != 1 || probs[0].Line != 2 || !strings.Contains(probs[0].Msg, reason) {
			t.Errorf("%s: %v", line, probs)
		}
		if c.Mouse != DefaultMouse() {
			t.Errorf("%s: a wrong value is in use", line)
		}
	}
}
