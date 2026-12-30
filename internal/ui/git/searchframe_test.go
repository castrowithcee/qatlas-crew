package git

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// The search of the commit message has one frame for each of its two fields, and a click puts the cursor there.
func TestSearchOfTheMessageHasOneFrame(t *testing.T) {
	for size, at := range map[string][2]int{"high": {160, 30}, "low": {160, 14}, "narrow": {60, 30}} {
		t.Run(size, func(t *testing.T) {
			f := opened(t, at[0], at[1], staged())
			f.press(letter('c'))
			f.press(tea.Key{Code: 'f', Mod: tea.ModCtrl})
			for _, r := range "main" {
				f.press(letter(r))
			}
			screen := strings.Join(f.screen(), "\n")
			if frames := strings.Count(screen, "╭"); frames > 2 || size == "high" && frames == 0 {
				t.Fatalf("%d frames\n%s", frames, screen)
			}
			x, y := f.find("⌕ main")
			click := tea.Mouse{Button: tea.MouseLeft, X: x + len("ma") + 2, Y: y}
			f.model.Update(tea.MouseClickMsg(click))
			f.send(tea.MouseReleaseMsg(click))
			f.press(letter('!'))
			f.see("ma!in")
		})
	}
}
