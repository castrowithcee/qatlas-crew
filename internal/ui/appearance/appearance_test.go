package appearance

import (
	"image/color"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

func TestUpdateFollowsTheTerminal(t *testing.T) {
	var s State
	for _, step := range []struct {
		msg  tea.Msg
		want Scheme
		asks bool
	}{
		{tea.FocusMsg{}, Unknown, true},
		{tea.BackgroundColorMsg{Color: color.White}, Light, false},
		{tea.BackgroundColorMsg{Color: color.Black}, Dark, false},
		{uv.LightColorSchemeEvent{}, Light, true},
		{uv.DarkColorSchemeEvent{}, Dark, true},
		{tea.BackgroundColorMsg{}, Dark, false},
	} {
		_, ask := s.Update(step.msg)
		if s.Scheme != step.want || (ask != nil) != step.asks {
			t.Errorf("after %T: scheme %d, asks %t", step.msg, s.Scheme, ask != nil)
		}
	}
}
