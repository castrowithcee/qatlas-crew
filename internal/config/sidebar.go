package config

import (
	"errors"

	"go.yaml.in/yaml/v3"
)

// SidebarSettings says how the sidebar is built.
type SidebarSettings struct {
	// Content says how the two lists show: SidebarTabs or SidebarStacked.
	Content string `yaml:"sidebar_content"`
	// WhenHidden says what a hidden sidebar leaves: SidebarStrip or SidebarGone.
	WhenHidden string `yaml:"sidebar_when_hidden"`
}

// The values of sidebar_content and sidebar_when_hidden.
const (
	SidebarTabs    = "tabs"
	SidebarStacked = "stacked"

	SidebarStrip = "strip"
	SidebarGone  = "gone"
)

// DefaultSidebar returns the sidebar settings used when nothing else is set.
func DefaultSidebar() SidebarSettings {
	return SidebarSettings{Content: SidebarTabs, WhenHidden: SidebarStrip}
}

func knownContent(s string) bool { return s == SidebarTabs || s == SidebarStacked }

func knownWhenHidden(s string) bool { return s == SidebarStrip || s == SidebarGone }

// set takes one setting of the sidebar, unknownSetting for any other.
func (s *SidebarSettings) set(name string, v *yaml.Node) string {
	switch name {
	case "sidebar_content":
		return setOneOf(name, v, &s.Content, knownContent, `"tabs" or "stacked"`)
	case "sidebar_when_hidden":
		return setOneOf(name, v, &s.WhenHidden, knownWhenHidden, `"strip" or "gone"`)
	}
	return unknownSetting
}

func (s SidebarSettings) validate() error {
	if !knownContent(s.Content) || !knownWhenHidden(s.WhenHidden) {
		return errors.New("sidebar_content or sidebar_when_hidden unknown")
	}
	return nil
}
