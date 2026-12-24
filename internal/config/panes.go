// The settings of the panes follow herdr (src/config/model.rs), Copyright herdr contributors, licensed under the
// Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package config

import (
	"errors"

	"go.yaml.in/yaml/v3"
)

// PaneSettings says how panes are framed. It follows ui.pane_borders, ui.pane_outer_borders, ui.pane_gaps,
// ui.pane_scrollbars and ui.show_agent_labels_on_pane_borders of herdr.
type PaneSettings struct {
	// Borders is BordersAuto, BordersAlways or BordersOff.
	Borders string `yaml:"pane_borders"`
	// OuterBorders draws the borders along the outside of the panes.
	OuterBorders bool `yaml:"pane_outer_borders"`
	// Gaps gives each pane of a split its own border.
	Gaps bool `yaml:"pane_gaps"`
	// Scrollbars leaves a column beside the output of a pane for its scrollbar.
	Scrollbars bool `yaml:"pane_scrollbars"`
	// AgentLabels names the agent and its folder in the border of a pane that has no name of its own. Unlike in
	// herdr that is the default.
	AgentLabels bool `yaml:"show_agent_labels_on_pane_borders"`
}

// The values of pane_borders.
const (
	BordersAuto   = "auto"
	BordersAlways = "always"
	BordersOff    = "off"
)

// DefaultPanes returns the pane settings used when nothing else is set.
func DefaultPanes() PaneSettings {
	return PaneSettings{Borders: BordersAuto, OuterBorders: true, Gaps: true, Scrollbars: true, AgentLabels: true}
}

func knownBorders(s string) bool { return s == BordersAuto || s == BordersAlways || s == BordersOff }

// set takes one setting of the panes, unknownSetting for any other.
func (p *PaneSettings) set(name string, v *yaml.Node) string {
	switch name {
	case "pane_borders":
		return p.setBorders(v)
	case "pane_outer_borders":
		return setSwitch(name, v, &p.OuterBorders)
	case "pane_gaps":
		return setSwitch(name, v, &p.Gaps)
	case "pane_scrollbars":
		return setSwitch(name, v, &p.Scrollbars)
	case "show_agent_labels_on_pane_borders":
		return setSwitch(name, v, &p.AgentLabels)
	}
	return unknownSetting
}

// setBorders also takes true for auto and false for off, as herdr does.
func (p *PaneSettings) setBorders(v *yaml.Node) string {
	var on bool
	if v.Tag == "!!bool" && v.Decode(&on) == nil {
		p.Borders = BordersOff
		if on {
			p.Borders = BordersAuto
		}
		return ""
	}
	return setOneOf("pane_borders", v, &p.Borders, knownBorders, `"auto", "always" or "off"`)
}

func (p PaneSettings) validate() error {
	if !knownBorders(p.Borders) {
		return errors.New("pane_borders unknown")
	}
	return nil
}
