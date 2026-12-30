package files

import (
	"image/color"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/appearance"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// seeMark checks that the first entry that reads as label has sign at the right of its name, none for "", and that its
// name has the color of style.
func (f *fixture) seeMark(label, sign string, style tui.TextStyle) {
	f.t.Helper()
	lines := f.screen()
	for y, line := range lines {
		before, after, ok := strings.Cut(line, label)
		if !ok {
			continue
		}
		if got := regexp.MustCompile(`^ *([•?MS!·]?)(  |$)`).FindStringSubmatch(after); got == nil || got[1] != sign {
			f.t.Errorf("%q has not the sign %q: %q", label, sign, line)
		}
		cells := uv.NewScreenBuffer(ansi.StringWidth(lines[0]), len(lines))
		uv.NewStyledString(f.model.View().Content).Draw(cells, cells.Bounds())
		want := uv.NewScreenBuffer(1, 1)
		uv.NewStyledString(look.Styles().Render(style, "x")).Draw(want, want.Bounds())
		x := ansi.StringWidth(before+label) - 2 // inside the name
		if got := cells.CellAt(x, y).Style.Fg; got != want.CellAt(0, 0).Style.Fg {
			f.t.Errorf("%q has the color %v, want %v", label, got, want.CellAt(0, 0).Style.Fg)
		}
		return
	}
	f.t.Errorf("no %q\n%s", label, strings.Join(lines, "\n"))
}

func TestGitStandsAtTheRightAndColorsTheName(t *testing.T) {
	t.Cleanup(func() { look.Use(look.Resolve("terminal", tui.ProfileANSI16, appearance.State{})) })
	for name, ground := range map[string]color.Color{"dark": color.Black, "light": color.White} {
		t.Run(name, func(t *testing.T) {
			d := newDisk()
			d.folders[key(d.root, "")] = []api.FileEntry{
				dir("built"), dir("mixed"), dir("quiet"), file("clash"), file("fresh"), file("later"), file("log"), file("old"), file("same"),
			}
			d.marks = map[string]string{
				"built": api.MarkIgnored, "mixed": api.MarkConflict, "clash": api.MarkConflict, "fresh": api.MarkNew,
				"later": api.MarkStaged, "log": api.MarkIgnored, "old": api.MarkModified,
			}
			f := start(t, 90, 20, d)
			f.send(tea.BackgroundColorMsg{Color: ground})
			f.listed()
			f.seeMark("▱ built/", "", tui.StyleHint)
			f.seeMark("▱ mixed/", "•", tui.StyleFail)
			f.seeMark("▱ quiet/", "", tui.StyleText)
			f.seeMark("▯ clash", "!", tui.StyleFail)
			f.seeMark("▯ fresh", "?", tui.StyleOK)
			f.seeMark("▯ later", "S", tui.StyleOK)
			f.seeMark("▯ log", "", tui.StyleHint)
			f.seeMark("▯ old", "M", tui.StyleWarn)
			f.seeMark("▯ same", "", tui.StyleText)

			d.set(func() {
				d.matches.Matches = []api.FileMatch{
					{Path: "mixed/found", Kind: api.FileKindFile, Mark: api.MarkConflict},
					{Path: "mixed/deep", Kind: api.FileKindDir, Mark: api.MarkModified},
					{Path: "quiet/found", Kind: api.FileKindFile},
				}
			})
			f.click("Find")
			f.type_("e")
			f.see("mixed/found")
			f.seeMark("mixed/found", "!", tui.StyleFail)
			f.seeMark("mixed/deep/", "•", tui.StyleWarn)
			f.seeMark("quiet/found", "", tui.StyleText)
		})
	}
}
