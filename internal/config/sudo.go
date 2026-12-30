package config

import (
	"fmt"
	"slices"

	"go.yaml.in/yaml/v3"
)

// The values of sudo_keep: how long sudo stays open once the password was given.
const (
	SudoOnce           = "once"
	SudoFiveMinutes    = "5m"
	SudoFifteenMinutes = "15m"
	SudoConnection     = "connection"
)

var sudoKeeps = []string{SudoOnce, SudoFiveMinutes, SudoFifteenMinutes, SudoConnection}

// SudoSettings say how sudo is used for files that need the rights of root.
type SudoSettings struct {
	Keep string `yaml:"sudo_keep"`
	// AskShared says whether a change with sudo asks first where others may write in a folder on the way.
	AskShared bool `yaml:"sudo_ask_shared"`
}

// DefaultSudo returns the sudo settings used when nothing else is set.
func DefaultSudo() SudoSettings { return SudoSettings{Keep: SudoFiveMinutes, AskShared: true} }

func (s *SudoSettings) set(name string, v *yaml.Node) string {
	switch name {
	case "sudo_ask_shared":
		return setSwitch(name, v, &s.AskShared)
	case "sudo_keep":
	default:
		return unknownSetting
	}
	var keep string
	if err := v.Decode(&keep); err != nil || !slices.Contains(sudoKeeps, keep) {
		return fmt.Sprintf("sudo_keep must be %q, %q, %q or %q. Fix the value or delete the line to use %q.",
			SudoOnce, SudoFiveMinutes, SudoFifteenMinutes, SudoConnection, s.Keep)
	}
	s.Keep = keep
	return ""
}

func (s SudoSettings) validate() error {
	if !slices.Contains(sudoKeeps, s.Keep) {
		return fmt.Errorf("sudo_keep unknown")
	}
	return nil
}
