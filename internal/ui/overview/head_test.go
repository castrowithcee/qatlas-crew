package overview

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/ui/appearance"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

func TestNoKeyStandsBelowOrOnTheActions(t *testing.T) {
	f := start(t, 100, 34, many(15))
	f.load()
	f.has("Cards", "Refresh")
	f.hasNot("v Cards", "s Sort", "m Menu")
	if last := f.screen()[33]; strings.Contains(last, "Filter") {
		t.Errorf("a bar below: %q", last)
	}
}

func TestEveryGroupHasATitleAndARuleInLightAndDark(t *testing.T) {
	t.Cleanup(func() { look.Use(look.Resolve("terminal", tui.ProfileANSI16, appearance.State{})) })
	f := start(t, 100, 34, many(15))
	agent(f)
	f.load()
	for _, cards := range []bool{false, true} {
		if cards {
			f.click("Cards")
		}
		f.has("Agents 1 ───", "clients 5 ───")
		for _, theme := range []string{"catppuccin mocha", "catppuccin latte"} {
			look.Use(look.Resolve(theme, tui.ProfileTrueColor, appearance.State{}))
			screen, _ := f.area.View(f.area.width, 33, true)
			rule := f.area.styles.Render(tui.StyleBorder, "─")
			color, _, _ := strings.Cut(rule, "─")
			if !strings.Contains(ansi.Strip(screen), "clients 5 ───") || color == "" || !strings.Contains(screen, color+"───") {
				t.Errorf("%s, cards %t: no title with a rule in the border color:\n%s", theme, cards, screen)
			}
		}
		look.Use(look.Resolve("terminal", tui.ProfileANSI16, appearance.State{}))
	}
}

func TestCtrlFTypesIntoTheFilter(t *testing.T) {
	f := start(t, 100, 34, many(15))
	f.load()
	f.send(tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl})
	if !f.area.at.typing {
		t.Fatal("ctrl+f did not reach the filter")
	}
	f.press("esc")
	if f.area.at.typing || !f.area.shown {
		t.Error("esc did not only end the typing")
	}
}

func TestRefreshReadsTheRepositoriesAgain(t *testing.T) {
	f := start(t, 100, 34, many(3))
	f.load()
	f.asked()
	f.click("Refresh")
	f.sync()
	f.wait("the repositories", func() bool { return f.area.running == 0 && len(f.area.at.queue) == 0 })
	if got := f.asked(); len(got) == 0 {
		t.Error("nothing was read")
	}
}
