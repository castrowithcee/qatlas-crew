// The settings of resumed agents follow herdr (src/config/model.rs), Apache-2.0.

package config

import (
	"fmt"

	"go.yaml.in/yaml/v3"
)

// Resume holds the settings of the agents after a restart of the machine.
type Resume struct {
	// ResumeAgents says whether agents continue their last conversation.
	ResumeAgents bool `yaml:"resume_agents"`
	// ResumeAgentsDelay is the pause in milliseconds between the starts of two of them, 0 for none.
	ResumeAgentsDelay int `yaml:"resume_agents_delay_ms"`
}

const maxResumeDelay = 60_000

// DefaultResume returns the settings used when nothing else is set.
func DefaultResume() Resume { return Resume{ResumeAgents: true, ResumeAgentsDelay: 100} }

func (r Resume) validate() error {
	if r.ResumeAgentsDelay < 0 || r.ResumeAgentsDelay > maxResumeDelay {
		return fmt.Errorf("resume_agents_delay_ms out of range")
	}
	return nil
}

// set takes one setting of resumed agents, unknownSetting for any other.
func (r *Resume) set(name string, v *yaml.Node) string {
	switch name {
	case "resume_agents":
		return setSwitch(name, v, &r.ResumeAgents)
	case "resume_agents_delay_ms":
		var n int
		if err := v.Decode(&n); err != nil || n < 0 || n > maxResumeDelay {
			return fmt.Sprintf("resume_agents_delay_ms must be a whole number from 0 to %d. Fix the value or delete the line to use %d.",
				maxResumeDelay, r.ResumeAgentsDelay)
		}
		r.ResumeAgentsDelay = n
	default:
		return unknownSetting
	}
	return ""
}
