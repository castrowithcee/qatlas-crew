package config

import (
	"strings"
	"testing"
)

func TestSidebarWidthsAndSwitches(t *testing.T) {
	c, probs := Parse("config.yaml", []byte("format: 1\n"))
	want := SidebarSettings{Content: SidebarTabs, WhenHidden: SidebarStrip, Width: 26, MinWidth: 18, MaxWidth: 36,
		Indicators: IndicatorDots}
	if len(probs) != 0 || c.Sidebar != want || !c.RedrawOnFocus || c.Tabs.AskSpaceName {
		t.Errorf("defaults %+v %t %t %v", c.Sidebar, c.RedrawOnFocus, c.Tabs.AskSpaceName, probs)
	}
	c, probs = Parse("config.yaml", []byte("format: 1\nsidebar_width: 40\nsidebar_min_width: 12\n"+
		"sidebar_max_width: 80\nsidebar_start_collapsed: true\nstatus_indicators: symbols\n"+
		"redraw_on_focus_gained: false\nprompt_new_workspace_name: true\n"))
	want = SidebarSettings{Content: SidebarTabs, WhenHidden: SidebarStrip, Width: 40, MinWidth: 12, MaxWidth: 80,
		StartCollapsed: true, Indicators: IndicatorSymbols}
	if len(probs) != 0 || c.Sidebar != want || c.RedrawOnFocus || !c.Tabs.AskSpaceName {
		t.Errorf("set %+v %t %t %v", c.Sidebar, c.RedrawOnFocus, c.Tabs.AskSpaceName, probs)
	}
}

func TestSidebarWidthAndSwitchProblems(t *testing.T) {
	for line, reason := range map[string]string{
		"sidebar_width: 0":             "from 1 to 65535",
		"sidebar_min_width: wide":      "from 1 to 65535",
		"sidebar_max_width: 70000":     "from 1 to 65535",
		"sidebar_min_width: 40":        "is greater than sidebar_max_width (36)",
		"sidebar_max_width: 10":        "sidebar_min_width (18) is greater",
		"sidebar_start_collapsed: 2":   "true or false",
		"status_indicators: emoji":     `"dots" or "symbols"`,
		"redraw_on_focus_gained: []":   "true or false",
		"prompt_new_workspace_name: x": "true or false",
		"tooltips: 2":                  "true or false",
	} {
		c, probs := Parse("config.yaml", []byte("format: 1\n"+line+"\n"))
		if len(probs) != 1 || probs[0].Line != 2 || !strings.Contains(probs[0].Msg, reason) {
			t.Errorf("%s: %v", line, probs)
		}
		if c.Sidebar != DefaultSidebar() || !c.RedrawOnFocus || c.Tabs.AskSpaceName {
			t.Errorf("%s: a wrong value is in use", line)
		}
	}
}
