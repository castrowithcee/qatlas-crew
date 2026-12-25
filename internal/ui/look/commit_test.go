package look

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/config"
)

func TestCommitColorsReadOnFills(t *testing.T) {
	for _, name := range config.Themes() {
		for _, profile := range []tui.ColorProfile{tui.ProfileTrueColor, tui.ProfileANSI256} {
			for _, term := range terminals {
				th := Resolve(name, profile, term)
				if th.Button.Bg == nil {
					continue // no fills
				}
				plain, selected := th.Commit(false), th.Commit(true)
				for what, s := range map[string]uv.Style{
					"branch": plain.Branch, "remote": plain.Remote, "tag": plain.Tag,
					"selected branch": selected.Branch, "selected remote": selected.Remote, "selected tag": selected.Tag,
					"selected hash": selected.Hash, "selected author": selected.Author, "selected number": selected.Number,
					"selected date": selected.Date,
				} {
					if _, slot := s.Fg.(ansi.BasicColor); !slot { // the terminal picks the color of a slot
						readableStyle(t, name+" "+what, s, term)
					}
				}
			}
		}
	}
}

func TestFieldsOfACommitStandApart(t *testing.T) {
	for _, name := range config.Themes() {
		for _, profile := range []tui.ColorProfile{tui.ProfileTrueColor, tui.ProfileANSI256, tui.ProfileANSI16} {
			for _, selected := range []bool{false, true} {
				c := Resolve(name, profile, terminals[0]).Commit(selected)
				seen := map[string]bool{}
				for _, s := range []uv.Style{c.Branch, c.Remote, c.Tag} {
					seen[s.String()] = true
				}
				if len(seen) != 3 {
					t.Errorf("%s, profile %v, selected %v: %v", name, profile, selected, c)
				}
			}
		}
	}
}

func TestPartsOfASelectedCommitKeepTheirColors(t *testing.T) {
	for _, name := range config.Themes() {
		th := Resolve(name, tui.ProfileTrueColor, terminals[0])
		c := th.Commit(true)
		seen := map[string]bool{}
		for _, s := range []uv.Style{c.Text, c.Hash, c.Date, c.Author} {
			seen[s.String()] = true
		}
		if len(seen) != 4 {
			t.Errorf("%s: %v", name, c)
		}
	}
}
