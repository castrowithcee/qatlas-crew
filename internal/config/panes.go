// The settings of the panes follow herdr (src/config/model.rs), Copyright herdr contributors, licensed under the
// Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package config

import (
	"errors"

	"go.yaml.in/yaml/v3"
)

// PaneSettings says how panes are framed. It follows ui.pane_borders, ui.pane_scrollbars and
// ui.show_agent_labels_on_pane_borders of herdr.
type PaneSettings struct {
	// Borders is BordersAlways or BordersOff.
	Borders string `yaml:"pane_borders"`
	// Scrollbars leaves a column beside the output of a pane for its scrollbar.
	Scrollbars bool `yaml:"pane_scrollbars"`
	// AgentLabels names the agent and its folder in the border of a pane that has no name of its own. Unlike in
	// herdr that is the default.
	AgentLabels bool `yaml:"show_agent_labels_on_pane_borders"`
}

// The values of pane_borders.
const (
	BordersAlways = "always"
	BordersOff    = "off"

	// bordersSplit framed only the panes of a tab that had several.
	bordersSplit = "auto"
)

// DefaultPanes returns the pane settings used when nothing else is set.
func DefaultPanes() PaneSettings {
	return PaneSettings{Borders: BordersOff, Scrollbars: true, AgentLabels: true}
}

func knownBorders(s string) bool { return s == BordersAlways || s == BordersOff }

// set takes one setting of the panes, unknownSetting for any other.
func (p *PaneSettings) set(name string, v *yaml.Node) string {
	switch name {
	case "pane_borders":
		return p.setBorders(v)
	case "pane_outer_borders", "pane_gaps": // of tabs with several panes, still in the files of users
		return ""
	case "pane_scrollbars":
		return setSwitch(name, v, &p.Scrollbars)
	case "show_agent_labels_on_pane_borders":
		return setSwitch(name, v, &p.AgentLabels)
	}
	return unknownSetting
}

// setBorders also takes true and false, as herdr does. True is auto there.
func (p *PaneSettings) setBorders(v *yaml.Node) string {
	if v.Tag == "!!bool" || v.Value == bordersSplit {
		p.Borders = BordersOff
		return ""
	}
	return setOneOf("pane_borders", v, &p.Borders, knownBorders, `"always" or "off"`)
}

func (p PaneSettings) validate() error {
	if !knownBorders(p.Borders) {
		return errors.New("pane_borders unknown")
	}
	return nil
}
