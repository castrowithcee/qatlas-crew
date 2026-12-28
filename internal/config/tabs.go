package config

import (
	"fmt"

	"go.yaml.in/yaml/v3"
)

// Tabs holds the settings of the tab row and of closing and creating tabs and spaces.
type Tabs struct {
	// AskName says whether a new tab asks for its name first.
	AskName bool `yaml:"tab_ask_name"`
	// ConfirmClose says when closing a tab or pane asks first: ConfirmRunning, ConfirmAlways or ConfirmNever.
	// ConfirmNever also closes a space without a question, as ui.confirm_close = false of herdr does.
	ConfirmClose string `yaml:"confirm_close"`
	// AskSpaceName says whether a new space asks for its name after its folder, as ui.prompt_new_workspace_name
	// of herdr does.
	AskSpaceName bool `yaml:"prompt_new_workspace_name"`
	// CloseSign says which tabs have the close sign: CloseSignActive, CloseSignEvery or CloseSignNone.
	CloseSign string `yaml:"tab_close_sign"`
	// MinWidth is the least width of a tab in columns: 4, 8 or 12.
	MinWidth int `yaml:"tab_min_width"`
	// EndLeftovers says whether closing a terminal ends the processes that detached from it, but no known
	// services.
	EndLeftovers bool `yaml:"close_ends_leftovers"`
}

// The values of confirm_close. Unless it is ConfirmNever, the last tab or pane of a space always asks.
const (
	ConfirmRunning = "running" // while a program runs in it
	ConfirmAlways  = "always"
	ConfirmNever   = "never"
)

// The values of tab_close_sign.
const (
	CloseSignActive = "active"
	CloseSignEvery  = "every"
	CloseSignNone   = "none"
)

// DefaultTabs returns the tab settings used when nothing else is set.
func DefaultTabs() Tabs {
	return Tabs{AskName: true, ConfirmClose: ConfirmRunning, CloseSign: CloseSignActive, MinWidth: 8}
}

func knownConfirm(s string) bool {
	return s == ConfirmRunning || s == ConfirmAlways || s == ConfirmNever
}

func knownCloseSign(s string) bool {
	return s == CloseSignActive || s == CloseSignEvery || s == CloseSignNone
}

func knownMinWidth(n int) bool { return n == 4 || n == 8 || n == 12 }

// set takes one setting of the tabs, unknownSetting for any other.
func (t *Tabs) set(name string, v *yaml.Node) string {
	switch name {
	case "tab_ask_name":
		var on bool
		if err := v.Decode(&on); err != nil {
			return "tab_ask_name must be true or false. Fix the value or delete the line to use true."
		}
		t.AskName = on
	case "prompt_new_workspace_name":
		return setSwitch(name, v, &t.AskSpaceName)
	case "confirm_close":
		return setOneOf(name, v, &t.ConfirmClose, knownConfirm,
			fmt.Sprintf("%q, %q or %q", ConfirmRunning, ConfirmAlways, ConfirmNever))
	case "close_ends_leftovers":
		return setSwitch(name, v, &t.EndLeftovers)
	case "tab_close_sign":
		return setOneOf(name, v, &t.CloseSign, knownCloseSign,
			fmt.Sprintf("%q, %q or %q", CloseSignActive, CloseSignEvery, CloseSignNone))
	case "tab_min_width":
		var n int
		if err := v.Decode(&n); err != nil || !knownMinWidth(n) {
			return fmt.Sprintf("tab_min_width must be 4, 8 or 12. Fix the value or delete the line to use %d.", t.MinWidth)
		}
		t.MinWidth = n
	default:
		return unknownSetting
	}
	return ""
}

// setOneOf takes a setting whose value is one of a few words.
func setOneOf(name string, v *yaml.Node, into *string, known func(string) bool, values string) string {
	var s string
	if err := v.Decode(&s); err != nil || !known(s) {
		return fmt.Sprintf("%s must be %s. Fix the value or delete the line to use %q.", name, values, *into)
	}
	*into = s
	return ""
}

func (t Tabs) validate() error {
	switch {
	case !knownConfirm(t.ConfirmClose):
		return fmt.Errorf("confirm_close unknown")
	case !knownCloseSign(t.CloseSign):
		return fmt.Errorf("tab_close_sign unknown")
	case !knownMinWidth(t.MinWidth):
		return fmt.Errorf("tab_min_width must be 4, 8 or 12")
	}
	return nil
}
