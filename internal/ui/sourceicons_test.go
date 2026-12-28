package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"
)

func TestSourceButtonsInEveryFormOfTheIcons(t *testing.T) {
	for name, tt := range map[string]struct{ setting, connect string }{
		"symbols": {"symbols", "+ Connect repository"}, "nerdfont": {"nerdfont", "\U000f0415 Connect repository"},
		"pictures": {"auto", "   Connect repository"},
	} {
		t.Run(name, func(t *testing.T) {
			f, _ := sourcesDevice(t, wide, 40)
			protocol := tea.ImageProtocolHalfBlocks // no pictures, unless the case is about them
			if name == "pictures" {
				protocol = tea.ImageProtocolKitty
			}
			f.send(tea.ImageSupportMsg{Protocol: protocol, CellWidth: 10, CellHeight: 20})
			f.model.side.Icons = func() string { return tt.setting }
			f.model.chooseIcons()
			f.openSources()
			f.settle()
			if !strings.Contains(f.text(), tt.connect) {
				t.Errorf("no %q\n%s", tt.connect, f.text())
			}
			styles, texts := f.model.iconStyles(), f.model.sources.texts
			for _, id := range iconedSourceTexts {
				icon, label := texts.icon(id), texts.Translator.Lookup(id)
				button := ansi.Strip(texts.iconed(styles.Button(tui.ButtonNormal, texts.Lookup(id), false)))
				foreign := "https://example.invalid/" + standIn(0, 1) + standIn(1, 2) + ".git"
				if got := texts.iconed(foreign); got != foreign {
					t.Errorf("an address reads %+q", got)
				}
				if icon == "" || strings.TrimSpace(button) != icon+" "+label {
					t.Errorf("the button %q reads %+q", label, button)
				}
			}
		})
	}
}
