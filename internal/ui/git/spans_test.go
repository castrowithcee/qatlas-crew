package git

import (
	"image/color"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/appearance"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// decorated are commits with everything that has a color.
func decorated() []api.GitCommit {
	all := []api.GitCommit{commitOf(5), commitOf(4), commitOf(3), commitOf(2)}
	all[0].Refs, all[0].Remotes = "HEAD -> main, tag: v1.8.0, origin/main, feat/checkout", []string{"origin/main"}
	all[0].Author, all[0].Subject = "Maximiliane Musterfrau", "Show the order number (#218) in every mail"
	all[1].Author = "日本日本日本日本" // cut to 13 cells
	all[1].Refs, all[1].Remotes = "origin/HEAD, origin/feat/checkout", []string{"origin/HEAD", "origin/feat/checkout"}
	all[2].Merge, all[2].Subject = true, "Merge pull request #217 from feat/stock"
	all[3].Refs, all[3].Subject = "tag: v1.7.0", "Release 1.7.0"
	return all
}

func TestHistoryColors(t *testing.T) {
	t.Cleanup(func() { look.Use(look.Resolve("terminal", tui.ProfileANSI16, appearance.State{})) })
	f, _ := withHistory(t, 120, 24, 40)
	f.click("History")
	h := f.history()
	h.log.all, h.log.more, h.log.sel = decorated(), false, 0
	for _, c := range []struct {
		name, theme string
		profile     tui.ColorProfile
	}{
		{"dark", "catppuccin mocha", tui.ProfileTrueColor},
		{"light", "catppuccin latte", tui.ProfileTrueColor},
		{"16", "terminal", tui.ProfileANSI16},
		{"no_color", "terminal", tui.ProfileMono},
	} {
		look.Use(look.Resolve(c.theme, c.profile, appearance.State{}))
		f.area.styles = look.Styles()
		f.snapshotColors("history_wide_"+c.name, 100, 8)
		f.snapshotColors("history_narrow_"+c.name, 40, 12)
	}
}

func TestCommitHeadColors(t *testing.T) {
	t.Cleanup(func() { look.Use(look.Resolve("terminal", tui.ProfileANSI16, appearance.State{})) })
	f, _ := withHistory(t, 120, 24, 40)
	f.click("History")
	look.Use(look.Resolve("catppuccin mocha", tui.ProfileTrueColor, appearance.State{}))
	f.area.styles = look.Styles()
	h := f.history()
	h.commit = h.newCommit(decorated()[0])
	h.commit.loaded = true
	f.snapshotColors("commit_head", 44, 10)
}

func TestSpansAreCutAtTheWidth(t *testing.T) {
	styles := look.Styles()
	red := uv.Style{Fg: color.RGBA{R: 0xff, A: 0xff}}
	spans := []span{{"日本", red}, {"abc", uv.Style{}}}
	for width := range 10 {
		if got := lipgloss.Width(render(styles, spans, width)); got > width {
			t.Errorf("%d cells in %d", got, width)
		}
	}
	if got := render(styles, spans[1:], 2); got != "a"+styles.Glyph(tui.GlyphEllipsis) {
		t.Errorf("cut to %q", got)
	}
}
