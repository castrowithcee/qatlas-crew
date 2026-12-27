package ui

import (
	"maps"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// besideFiles is a space with files and git in two groups, and terminals behind them.
func besideFiles(s *state.Session) {
	sp, _ := s.FindSpace(s.NewSpace("one", ""))
	left := sp.Tabs[0]
	right, _ := s.SplitStack(left.Stack, state.Right, 0, "", "")
	_, t, _ := s.FindTab(right)
	_, _ = s.NewTabOf(state.Content{Kind: state.KindFiles, Dir: "/work"}, sp.ID, left.Stack, "", "")
	_, _ = s.NewTabOf(state.Content{Kind: state.KindGit, Dir: "/work"}, sp.ID, t.Stack, "", "")
}

// showFiles has the tabs without a terminal in sight in both groups.
func showFiles(t *testing.T) *fixture {
	t.Helper()
	f := start(t, 100, 20, besideFiles)
	f.server.Change(func(s *state.Session) {
		for _, kind := range []state.Kind{state.KindGit, state.KindFiles} {
			_ = s.SelectTab("c1", s.Spaces[0].Showing(kind, "").ID)
		}
	})
	f.settle()
	if _, tab := f.client.Tab(); tab.Kind != state.KindFiles || f.client.Focused() != "" || len(f.client.Shown()) != 2 {
		t.Fatalf("tab %+v", tab)
	}
	return f
}

func TestTabsWithoutATerminalBreakNothing(t *testing.T) {
	names := slices.DeleteFunc(slices.Sorted(maps.Keys(actions)), func(name string) bool {
		return name == actDetach || name == "update" || name == "doctor" // not about tabs, and they need more around them
	})
	for _, name := range append(names, "") {
		t.Run(name, func(t *testing.T) {
			f := showFiles(t)
			if do := actions[name]; do != nil {
				f.model.client.Ordered(func() { do(f.model) })
			}
			f.settle()
			f.model.View()
			f.send(tea.KeyPressMsg{Code: 'x', Text: "x"}, tea.PasteMsg{Content: "text"})
			for _, b := range []tea.MouseButton{tea.MouseLeft, tea.MouseMiddle, tea.MouseRight} {
				f.send(tea.MouseClickMsg{X: 70, Y: 10, Button: b}, tea.MouseReleaseMsg{X: 70, Y: 10, Button: b})
			}
			f.send(tea.MouseWheelMsg{X: 70, Y: 10, Button: tea.MouseWheelDown})
			f.settle()
			f.model.View()
		})
	}
}
