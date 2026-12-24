// The settings of the sidebar follow herdr (src/config/model.rs and src/config.rs), Copyright herdr contributors,
// licensed under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package config

import (
	"errors"
	"fmt"

	"go.yaml.in/yaml/v3"
)

// SidebarSettings says how the sidebar is built. All but Content and WhenHidden follow ui.sidebar_width,
// ui.sidebar_min_width, ui.sidebar_max_width, ui.sidebar_start_collapsed and ui.status_indicators of herdr.
type SidebarSettings struct {
	// Content says how the two lists show: SidebarTabs or SidebarStacked.
	Content string `yaml:"sidebar_content"`
	// WhenHidden says what a hidden sidebar leaves: SidebarStrip or SidebarGone.
	WhenHidden string `yaml:"sidebar_when_hidden"`
	// Width is the width until the edge is dragged, kept within MinWidth and MaxWidth.
	Width    int `yaml:"sidebar_width"`
	MinWidth int `yaml:"sidebar_min_width"`
	MaxWidth int `yaml:"sidebar_max_width"`
	// StartCollapsed hides the sidebar of a client that has not hidden or shown it before.
	StartCollapsed bool `yaml:"sidebar_start_collapsed"`
	// Indicators says how the status of agents shows: IndicatorDots or IndicatorSymbols.
	Indicators string `yaml:"status_indicators"`
}

// The values of sidebar_content, sidebar_when_hidden and status_indicators.
const (
	SidebarTabs    = "tabs"
	SidebarStacked = "stacked"

	SidebarStrip = "strip"
	SidebarGone  = "gone"

	IndicatorDots    = "dots"
	IndicatorSymbols = "symbols"
)

// The default widths of the sidebar, and the most a width can be.
const (
	DefaultSidebarWidth    = 26
	DefaultSidebarMinWidth = 18
	DefaultSidebarMaxWidth = 36
	widestSidebar          = 65535
)

// DefaultSidebar returns the sidebar settings used when nothing else is set.
func DefaultSidebar() SidebarSettings {
	return SidebarSettings{Content: SidebarTabs, WhenHidden: SidebarStrip, Width: DefaultSidebarWidth,
		MinWidth: DefaultSidebarMinWidth, MaxWidth: DefaultSidebarMaxWidth, Indicators: IndicatorDots}
}

func knownContent(s string) bool { return s == SidebarTabs || s == SidebarStacked }

func knownWhenHidden(s string) bool { return s == SidebarStrip || s == SidebarGone }

func knownIndicators(s string) bool { return s == IndicatorDots || s == IndicatorSymbols }

func knownSidebarWidth(n int) bool { return n >= 1 && n <= widestSidebar }

// set takes one setting of the sidebar, unknownSetting for any other.
func (s *SidebarSettings) set(name string, v *yaml.Node) string {
	switch name {
	case "sidebar_content":
		return setOneOf(name, v, &s.Content, knownContent, `"tabs" or "stacked"`)
	case "sidebar_when_hidden":
		return setOneOf(name, v, &s.WhenHidden, knownWhenHidden, `"strip" or "gone"`)
	case "sidebar_width":
		return setSidebarWidth(name, v, &s.Width)
	case "sidebar_min_width":
		return setSidebarWidth(name, v, &s.MinWidth)
	case "sidebar_max_width":
		return setSidebarWidth(name, v, &s.MaxWidth)
	case "sidebar_start_collapsed":
		return setSwitch(name, v, &s.StartCollapsed)
	case "status_indicators":
		return setOneOf(name, v, &s.Indicators, knownIndicators, `"dots" or "symbols"`)
	}
	return unknownSetting
}

func setSidebarWidth(name string, v *yaml.Node, to *int) string {
	var n int
	if err := v.Decode(&n); err != nil || !knownSidebarWidth(n) {
		return fmt.Sprintf("%s must be a whole number from 1 to %d. Fix the value or delete the line to use %d.",
			name, widestSidebar, *to)
	}
	*to = n
	return ""
}

// checkBounds puts both bounds back to their defaults if the least width is above the greatest, and reports that
// at the line of the file which set one of them last.
func (s *SidebarSettings) checkBounds(root *yaml.Node, fail func(int, string) Problem) []Problem {
	if s.MinWidth <= s.MaxWidth {
		return nil
	}
	line := 0
	for i := 0; i+1 < len(root.Content); i += 2 {
		if k := root.Content[i].Value; k == "sidebar_min_width" || k == "sidebar_max_width" {
			line = root.Content[i+1].Line
		}
	}
	msg := fmt.Sprintf("sidebar_min_width (%d) is greater than sidebar_max_width (%d). "+
		"Fix the value or delete the line to use %d and %d.",
		s.MinWidth, s.MaxWidth, DefaultSidebarMinWidth, DefaultSidebarMaxWidth)
	s.MinWidth, s.MaxWidth = DefaultSidebarMinWidth, DefaultSidebarMaxWidth
	return []Problem{fail(line, msg)}
}

func (s SidebarSettings) validate() error {
	switch {
	case !knownContent(s.Content) || !knownWhenHidden(s.WhenHidden):
		return errors.New("sidebar_content or sidebar_when_hidden unknown")
	case !knownIndicators(s.Indicators):
		return errors.New("status_indicators unknown")
	case !knownSidebarWidth(s.Width) || !knownSidebarWidth(s.MinWidth) || !knownSidebarWidth(s.MaxWidth) ||
		s.MinWidth > s.MaxWidth:
		return errors.New("sidebar widths out of range")
	}
	return nil
}
