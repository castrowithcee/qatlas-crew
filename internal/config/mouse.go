// The settings of the mouse and the parser of the modifier keys follow herdr (src/config/model.rs), Copyright
// herdr contributors, licensed under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package config

import (
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Mouse holds the settings of the mouse. They follow ui.mouse_capture, ui.copy_on_select,
// ui.mouse_scroll_lines and ui.right_click_passthrough_modifier of herdr.
type Mouse struct {
	// Capture says whether qcrew takes the mouse for itself.
	Capture bool `yaml:"mouse_capture"`
	// CopyOnSelect copies what is selected on release. Without it ctrl+c does.
	CopyOnSelect bool `yaml:"copy_on_select"`
	// ScrollLines is how far one step of the wheel moves the output of a pane.
	ScrollLines int `yaml:"mouse_scroll_lines"`
	// RightClickModifier are the modifier keys that hand a right click to the program, "" for none.
	RightClickModifier string `yaml:"right_click_passthrough_modifier"`
}

const (
	defaultScrollLines = 3
	maxScrollLines     = 65535
)

// DefaultMouse returns the mouse settings used when nothing else is set.
func DefaultMouse() Mouse {
	return Mouse{Capture: true, CopyOnSelect: true, ScrollLines: defaultScrollLines}
}

var passKeyNames = map[string]string{
	"ctrl": "ctrl", "control": "ctrl", "alt": "alt", "option": "alt",
	"cmd": "super", "command": "super", "super": "super", "meta": "meta", "hyper": "hyper",
}

// Passthrough are the modifier keys of RightClickModifier as "ctrl", "alt", "super", "meta" and "hyper",
// nil for none.
func (m Mouse) Passthrough() []string {
	names, _ := parseModifiers(m.RightClickModifier)
	return names
}

// parseModifiers reads a combination such as "ctrl+alt". Shift is refused, as in herdr: terminals keep it
// for selecting past the program.
func parseModifiers(s string) (names []string, ok bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "", "off", "none", "disabled":
		return nil, true
	}
	for _, part := range strings.Split(s, "+") {
		name, known := passKeyNames[strings.TrimSpace(part)]
		if !known {
			return nil, false
		}
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names, true
}

// set takes one setting of the mouse, unknownSetting for any other.
func (m *Mouse) set(name string, v *yaml.Node) string {
	switch name {
	case "mouse_capture":
		return setSwitch(name, v, &m.Capture)
	case "copy_on_select":
		return setSwitch(name, v, &m.CopyOnSelect)
	case "mouse_scroll_lines":
		var n int
		if err := v.Decode(&n); err != nil || n < 1 || n > maxScrollLines {
			return fmt.Sprintf("mouse_scroll_lines must be a whole number from 1 to %d. Fix the value or delete the line to use %d.",
				maxScrollLines, m.ScrollLines)
		}
		m.ScrollLines = n
	case "right_click_passthrough_modifier":
		var s string
		err := v.Decode(&s)
		if _, ok := parseModifiers(s); err != nil || !ok {
			return "right_click_passthrough_modifier must be empty, off, or ctrl, alt, super, meta or hyper joined " +
				"with +, without shift. Fix the value or delete the line to pass nothing."
		}
		m.RightClickModifier = s
	default:
		return unknownSetting
	}
	return ""
}

func (m Mouse) validate() error {
	if m.ScrollLines < 1 || m.ScrollLines > maxScrollLines {
		return fmt.Errorf("mouse_scroll_lines out of range")
	}
	if _, ok := parseModifiers(m.RightClickModifier); !ok {
		return fmt.Errorf("right_click_passthrough_modifier is not allowed")
	}
	return nil
}
