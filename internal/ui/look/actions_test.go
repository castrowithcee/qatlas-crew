package look

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"
)

func TestEveryActionIconShowsAsOneCellInEveryForm(t *testing.T) {
	set := NewIcons([]string{})
	files := map[tui.IconName]bool{IconFile: true, IconCode: true, IconText: true, IconSettings: true}
	if err := set.Check(IconNames()...); err != nil {
		t.Fatal(err)
	}
	for _, form := range []tui.IconChoice{{NoPictures: true}, {Form: tui.IconNerdFont}} {
		if err := set.Choose(form); err != nil {
			t.Fatal(err)
		}
		styles := Current().Kit.WithIcons(set)
		seen := map[string]tui.IconName{}
		for _, name := range IconNames() {
			view, images := set.Place(styles, styles.Icon(name), 1, 1)
			glyph := strings.TrimSpace(ansi.Strip(view))
			if len(images) != 0 || ansi.StringWidth(glyph) != 1 {
				t.Errorf("%+v %s: %q and %d images, want one cell", form, name, glyph, len(images))
			}
			// The kit draws a folder alike for the areas and the files, and here all files have one symbol.
			if other, twice := seen[glyph]; twice && !(files[other] && files[name]) {
				t.Errorf("%+v: %s and %s both show as %q", form, other, name, glyph)
			}
			seen[glyph] = name
		}
	}
}

func TestActionIconIgnoresCountsAndSigns(t *testing.T) {
	for label, want := range map[string]tui.IconName{
		"Git 3": IconGit, "Push ↑2": IconUp, "Sort: name": ActionIcon("Sort"), "Menu ↑": IconMenu,
		"↯ Actions": IconActions, "Cancel": "", "OK": "",
	} {
		if got := ActionIcon(label); got != want {
			t.Errorf("%q: %q, want %q", label, got, want)
		}
	}
}

func TestMenuAndActionsDiffer(t *testing.T) {
	if ActionIcon("Menu") == ActionIcon("Actions") {
		t.Error("the menu and the list of actions have the same icon")
	}
}

// On a fill the blanks around the names part the buttons; without one, as here by default, a plain blank does.
func TestToolbarLeavesNoBlankBetweenFilledButtons(t *testing.T) {
	old := Current()
	defer Use(old)
	filledTheme := old
	filledTheme.Button = filled("#202020", "#f0f0f0")
	Use(filledTheme)
	lines, targets := Toolbar(40, []Action{{Label: "Edit"}, {Label: "Split"}})
	if ansi.Strip(lines[0]) != " Edit  Split " || targets[1].Rect.X != 6 {
		t.Errorf("%q, %v", ansi.Strip(lines[0]), targets[1].Rect)
	}
}

func TestSomeActionsShowTheirIconAlone(t *testing.T) {
	styles := Current().Kit.WithIcons(NewIcons([]string{}))
	undo := styles.Icon(IconUndo)
	if got := Labeled(styles, "Undo"); got != undo {
		t.Errorf("%q", got)
	}
	if got := Iconed(styles, []Action{{ID: "undo", Label: "Undo"}, {Label: "Find"}}); got[0].Label != "" || got[0].Icon != undo || got[1].Label != "Find" {
		t.Errorf("%+v", got)
	}
}

func TestMovingShowsAnArrowInItsDirection(t *testing.T) {
	for label, want := range map[string]tui.IconName{
		"Move right": IconMove, "Move left": IconLeft, "Move up": IconUp, "Move down": IconDown,
		"Move to front": IconLeft, "Move to back": IconMove,
		"Move the tab to the front": IconLeft, "Move the tab to the back": IconMove,
	} {
		if got := ActionIcon(label); got != want {
			t.Errorf("%q: %q, want %q", label, got, want)
		}
	}
	styles := Current().Kit.WithIcons(NewIcons([]string{}))
	seen := map[string]bool{}
	for _, name := range []tui.IconName{IconMove, IconLeft, IconUp, IconDown} {
		seen[styles.Icon(name)] = true
	}
	if len(seen) != 4 {
		t.Errorf("the four directions show %d different icons", len(seen))
	}
}
