package ui

import (
	"image"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// icons are the pictures of the tab row, which have no key, by column.
func (f *fixture) icons() map[int]image.Image {
	out := map[int]image.Image{}
	for _, im := range f.model.View().Images {
		if im.Key == "" && im.Y == 0 {
			out[im.X] = im.Image
		}
	}
	return out
}

func (f *fixture) barRow() string {
	f.t.Helper()
	f.settle()
	row, _, _ := strings.Cut(f.text(), "\n")
	return row
}

func TestEveryNamedIconHasASymbol(t *testing.T) {
	set := look.NewIcons([]string{})
	if err := set.Check(look.IconNames()...); err != nil {
		t.Fatal(err)
	}
	styles := look.Current().Kit.WithIcons(set)
	for _, name := range look.IconNames() {
		view, images := set.Place(styles, styles.Icon(name), 2, 1)
		if len(images) != 0 || strings.TrimSpace(view) == "" {
			t.Errorf("%s: %q and %d images, want a symbol", name, view, len(images))
		}
	}
}

func TestIconsShowAsTheTerminalAndTheSettingAllow(t *testing.T) {
	f, path := startSettings(t, wide, 24, "format: 1\n")
	if row := f.barRow(); !strings.Contains(row, "◫ Split") || !strings.Contains(row, "↯ Actions") || len(f.icons()) != 0 {
		t.Errorf("symbols: %q, %d pictures", row, len(f.icons()))
	}
	f.send(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty, CellWidth: 10, CellHeight: 20})
	if row := f.barRow(); strings.Contains(row, "◫") || len(f.icons()) < 2 {
		t.Errorf("pictures: %q, %d pictures", row, len(f.icons()))
	}
	f.model.openSettings()
	f.settle()
	f.model.saveSetting(f.page(), "icons", "symbols")
	f.settle()
	if len(f.icons()) != 0 {
		t.Errorf("symbols chosen: %d pictures stay", len(f.icons()))
	}
	f.model.saveSetting(f.page(), "icons", "nerdfont")
	f.send(tea.ImageSupportMsg{Protocol: tea.ImageProtocolHalfBlocks})
	f.model.closePopup()
	f.settle()
	if row := f.barRow(); !strings.Contains(row, "\uf0db Split") {
		t.Errorf("nerd font: %q", row)
	}
	f.wantFile(path, "format: 1\nicons: nerdfont\n")
}

func TestHoverAndActiveStateColorTheIcon(t *testing.T) {
	f := start(t, wide, 24, onePane)
	f.settle()
	x, y := f.find("splitpane")
	style := func(at int) uv.Style { return f.frame().CellAt(x+at, y).Style }
	cold := style(1)
	f.send(tea.MouseMotionMsg{X: x + 3, Y: y})
	f.settle()
	if hot := style(1); hot == cold || hot != style(3) {
		t.Errorf("the icon under the pointer is %+v, the name %+v, cold %+v", hot, style(3), cold)
	}

	f, _, _ = withAreas(t, wide, 8)
	f.send(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty, CellWidth: 10, CellHeight: 20})
	f.settle()
	x, _ = f.find("area:2")
	idle := f.icons()[x+1]
	f.on("area:2")
	f.settle()
	x, _ = f.find("area:2")
	if active := f.icons()[x+1]; idle == nil || active == nil || active == idle {
		t.Errorf("the picture of the active area keeps its color: %p, %p", idle, active)
	}
}

func TestActionsCarryTheirIcon(t *testing.T) {
	f, _, _ := withAreas(t, wide, 24)
	f.press("ctrl+space")
	f.settle()
	for _, want := range []string{"◫ Split right", "⊟ Split down"} {
		if !strings.Contains(f.text(), want) {
			t.Errorf("%q is missing:\n%s", want, f.text())
		}
	}
	f.press("esc")
	f.send(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty, CellWidth: 10, CellHeight: 20})
	f.settle()
	before := len(f.model.View().Images)
	f.press("ctrl+space")
	f.settle()
	below := 0
	for _, im := range f.model.View().Images {
		if im.Key == "" && im.Y > 0 {
			below++
		}
	}
	if below < 2 || strings.Contains(f.text(), "◫") {
		t.Errorf("%d pictures in the list:\n%s", below, f.text())
	}
	f.press("esc")
	f.settle()
	if left := len(f.model.View().Images); left != before {
		t.Errorf("%d pictures after the list, %d before it", left, before)
	}
}

func TestBarsInEveryFormOfTheIcons(t *testing.T) {
	for name, setting := range map[string]string{"symbols": "symbols", "nerdfont": "nerdfont", "pictures": "auto"} {
		t.Run(name, func(t *testing.T) {
			f, _, _ := withAreas(t, wide, 12)
			protocol := tea.ImageProtocolHalfBlocks // no pictures, unless the case is about them
			if name == "pictures" {
				protocol = tea.ImageProtocolKitty
			}
			f.send(tea.ImageSupportMsg{Protocol: protocol, CellWidth: 10, CellHeight: 20})
			f.model.side.Icons = func() string { return setting }
			f.model.chooseIcons()
			f.model.relayout()
			f.settle()
			if pictures := len(f.model.View().Images); (pictures > 0) != (name == "pictures") {
				t.Errorf("%d pictures", pictures)
			}
			f.snapshot("icons_" + name)
		})
	}
}

func TestEveryListedActionHasAnIcon(t *testing.T) {
	for _, a := range config.Actions {
		if look.ActionIcon(a.Help) == "" {
			t.Errorf("%q has no icon", a.Help)
		}
	}
}
