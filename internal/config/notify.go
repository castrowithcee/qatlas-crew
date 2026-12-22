package config

import (
	"fmt"

	"go.yaml.in/yaml/v3"
)

// Notify holds the settings for agents that wait or have finished. Ways, sound
// switches and file names follow ui.toast and ui.sound of herdr.
type Notify struct {
	// Delivery is one of the Delivery values.
	Delivery string `yaml:"notify_delivery"`
	// Sound says whether a sound plays, whatever Delivery says.
	Sound bool `yaml:"notify_sound"`
	// SoundPath replaces the sound of both events, the other two that of one.
	// A relative path starts at the folder of the settings file.
	SoundPath        string `yaml:"notify_sound_path,omitempty"`
	SoundDonePath    string `yaml:"notify_sound_done_path,omitempty"`
	SoundRequestPath string `yaml:"notify_sound_request_path,omitempty"`
	// SoundAgents switches the sound per agent id: default, on or off.
	SoundAgents map[string]string `yaml:"notify_sound_agents,omitempty"`
}

// The values of notify_delivery.
const (
	DeliveryOff      = "off"
	DeliveryCrew     = "crew"
	DeliveryTerminal = "terminal"
	DeliverySystem   = "system"
)

func knownDelivery(s string) bool {
	switch s {
	case DeliveryOff, DeliveryCrew, DeliveryTerminal, DeliverySystem:
		return true
	}
	return false
}

// SoundFor reports whether the agent with this id may sound.
func (n Notify) SoundFor(agent string) bool { return n.Sound && n.SoundAgents[agent] != "off" }

func (n *Notify) set(name string, v *yaml.Node) string {
	switch name {
	case "notify_delivery":
		var s string
		if err := v.Decode(&s); err != nil || !knownDelivery(s) {
			return fmt.Sprintf("notify_delivery must be %q, %q, %q or %q. Fix the value or delete the line to use %q.",
				DeliveryOff, DeliveryCrew, DeliveryTerminal, DeliverySystem, n.Delivery)
		}
		n.Delivery = s
	case "notify_sound":
		var on bool
		if err := v.Decode(&on); err != nil {
			return "notify_sound must be true or false. Fix the value or delete the line to use false."
		}
		n.Sound = on
	case "notify_sound_path":
		return setPath(name, v, &n.SoundPath)
	case "notify_sound_done_path":
		return setPath(name, v, &n.SoundDonePath)
	case "notify_sound_request_path":
		return setPath(name, v, &n.SoundRequestPath)
	case "notify_sound_agents":
		return n.setAgents(v)
	default:
		return unknownSetting
	}
	return ""
}

func setPath(name string, v *yaml.Node, to *string) string {
	var s string
	if err := v.Decode(&s); err != nil || s == "" {
		return name + " must be the path of a sound file. Fix the value or delete the line."
	}
	*to = s
	return ""
}

func (n *Notify) setAgents(v *yaml.Node) string {
	const wrong = `notify_sound_agents must list agents as "name: default", "name: on" or "name: off". ` +
		"Fix the value or delete the lines."
	var agents map[string]string
	if err := v.Decode(&agents); err != nil {
		return wrong
	}
	for _, s := range agents {
		if s != "default" && s != "on" && s != "off" {
			return wrong
		}
	}
	n.SoundAgents = agents
	return ""
}
