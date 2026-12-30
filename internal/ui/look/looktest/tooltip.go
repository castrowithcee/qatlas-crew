package looktest

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// WantKeyTip rests the pointer on the first label on the screen of m and checks that the tooltip ends with the key, as
// the kit draws keys, and has it nowhere in brackets.
func WantKeyTip(t *testing.T, m tea.Model, label, key string) {
	t.Helper()
	x, y := -1, -1
	for i, line := range strings.Split(screenOf(m), "\n") {
		if before, _, ok := strings.Cut(line, label); ok {
			x, y = ansi.StringWidth(before), i
			break
		}
	}
	if x < 0 {
		t.Fatalf("no %q on:\n%s", label, screenOf(m))
	}
	WantKeyTipAt(t, m, x, y, key)
}

// WantKeyTipAt is WantKeyTip for the button at x, y.
func WantKeyTipAt(t *testing.T, m tea.Model, x, y int, key string) {
	t.Helper()
	_, cmd := m.Update(tea.MouseMotionMsg{X: x, Y: y})
	if !endsWithKey(m, key) { // beside a button that showed one it comes at once
		for _, tick := range tipTicks(cmd) {
			m.Update(tick)
		}
	}
	screen := screenOf(m)
	if strings.Contains(screen, "("+key+")") {
		t.Errorf("the key stands in brackets:\n%s", screen)
	}
	if !endsWithKey(m, key) {
		t.Errorf("no tooltip with the key %q in the accent color:\n%s", key, screen)
	}
}

func endsWithKey(m tea.Model, key string) bool {
	lines := strings.Split(screenOf(m), "\n")
	cells := cellsOf(m.View().Content, ansi.StringWidth(lines[0]), len(lines))
	want := cellsOf(look.Styles().Render(tui.StyleFooterKey, key), len(key), 1).CellAt(0, 0).Style
	for y, line := range lines {
		before, _, ok := strings.Cut(line, " "+key+" ")
		if !ok {
			continue
		}
		at := cells.CellAt(ansi.StringWidth(before)+1, y).Style
		if at.Fg == want.Fg && at.Attrs == want.Attrs {
			return true
		}
	}
	return false
}

func screenOf(m tea.Model) string { return ansi.Strip(m.View().Content) }

func cellsOf(content string, width, height int) uv.ScreenBuffer {
	screen := uv.NewScreenBuffer(width, height)
	uv.NewStyledString(content).Draw(screen, screen.Bounds())
	return screen
}

// tipTicks runs cmd and returns the ticks of the tooltip it brings.
func tipTicks(cmd tea.Cmd) (out []tea.Msg) {
	if cmd == nil {
		return nil
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			out = append(out, tipTicks(c)...)
		}
	case tui.TooltipTick:
		out = append(out, msg)
	}
	return out
}
