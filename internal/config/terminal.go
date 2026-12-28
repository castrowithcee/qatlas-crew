// The settings of new panes follow herdr (src/config/model.rs), Apache-2.0.

package config

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Terminal holds the settings of what a new pane starts and where.
type Terminal struct {
	// DefaultShell is the program of a new pane without one of its own, "" for that of the system.
	DefaultShell string `yaml:"default_shell"`
	// ShellMode says whether it is a login shell: ShellAuto (on macOS only), ShellLogin or ShellNonLogin.
	ShellMode string `yaml:"shell_mode"`
	// NewCwd says where a new pane without a folder of its own starts: CwdFollow, CwdHome, CwdCurrent or a path.
	NewCwd string `yaml:"new_cwd"`
	// TempFolder gives a new pane its own folder for temporary files, which goes with the pane.
	TempFolder bool `yaml:"terminal_temp_folder"`
}

// The values of shell_mode.
const (
	ShellAuto     = "auto"
	ShellLogin    = "login"
	ShellNonLogin = "non_login"
)

// The words of new_cwd. Every other value is a folder.
const (
	CwdFollow  = "follow" // that of the pane used last
	CwdHome    = "home"
	CwdCurrent = "current" // that of the server
)

// DefaultTerminal returns the settings of new panes used when nothing else is set.
func DefaultTerminal() Terminal {
	return Terminal{ShellMode: ShellAuto, NewCwd: CwdFollow, TempFolder: true}
}

func knownShellMode(s string) bool { return s == ShellAuto || s == ShellLogin || s == ShellNonLogin }

func (t Terminal) validate() error {
	if !knownShellMode(t.ShellMode) {
		return fmt.Errorf("shell_mode unknown")
	}
	return nil
}

// set takes one setting of new panes, unknownSetting for any other.
func (t *Terminal) set(name string, v *yaml.Node) string {
	switch name {
	case "default_shell":
		var s string
		if err := v.Decode(&s); err != nil {
			return "default_shell must be the name or path of a program. Fix the value or delete the line to use that of the system."
		}
		t.DefaultShell = s
	case "shell_mode":
		return setOneOf(name, v, &t.ShellMode, knownShellMode,
			fmt.Sprintf("%s, %s or %s", ShellAuto, ShellLogin, ShellNonLogin))
	case "new_cwd":
		s := v.Value // a plain ~ is null to YAML
		if v.Tag != "!!null" || s != "~" {
			s = ""
			if err := v.Decode(&s); err != nil {
				return "new_cwd must be follow, home, current or a folder. Fix the value or delete the line to use follow."
			}
		}
		if word := strings.TrimSpace(s); word == "" {
			s = CwdFollow
		} else if word == CwdFollow || word == CwdHome || word == CwdCurrent {
			s = word
		}
		t.NewCwd = s
	case "terminal_temp_folder":
		return setSwitch(name, v, &t.TempFolder)
	default:
		return unknownSetting
	}
	return ""
}
