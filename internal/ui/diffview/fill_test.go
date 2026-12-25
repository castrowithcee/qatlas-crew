package diffview

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/highlight/code"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/ui/appearance"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

var sample = Diff{Name: "a.go", Hunks: []Hunk{{OldStart: 1, NewStart: 1, Section: "func f()", Lines: []Line{
	{Sign: ' ', Text: "// kept"},
	{Sign: '-', Text: "\tsum += round(a * 日本)"},
	{Sign: '+', Text: "\tsum += a * 日本"},
	{Sign: '+', Text: "added"},
}}}}

func drawn(t *testing.T, theme string, profile tui.ColorProfile, width int, set func(*View)) []uv.Line {
	t.Helper()
	v := New(look.Resolve(theme, profile, appearance.State{}).Kit, code.New())
	v.SetSelectable(true)
	v.Set(sample)
	if set != nil {
		set(v)
	}
	var out []uv.Line
	for _, line := range v.Draw(width, 10) {
		b := uv.NewScreenBuffer(max(ansi.StringWidth(line), 1), 1)
		uv.NewStyledString(line).Draw(b, b.Bounds())
		out = append(out, b.Line(0))
	}
	return out
}

// backgrounds are the fills of the cells from, to of a line.
func backgrounds(line uv.Line, from, to int) (out []string) {
	for x := from; x < to; x++ {
		c := line.At(x)
		if c == nil || c.Width == 0 {
			continue
		}
		s := ""
		if c.Style.Bg != nil {
			r, g, b, _ := c.Style.Bg.RGBA()
			s = string([]byte{byte(r >> 8), byte(g >> 8), byte(b >> 8)})
		}
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func TestChangedLinesAreFilledOverTheWholeWidth(t *testing.T) {
	for _, theme := range []string{"catppuccin mocha", "catppuccin latte"} {
		for _, profile := range []tui.ColorProfile{tui.ProfileTrueColor, tui.ProfileANSI256} {
			if look.DiffColors(look.Resolve(theme, profile, appearance.State{}).Kit) == nil {
				continue // a light theme of the kit without fills in 256
			}
			for _, left := range []int{0, 1} {
				side := func(v *View) { v.Sideways(left); v.MarkCursor(); v.MoveCursor(2); v.MarkCursor() }
				one := drawn(t, theme, profile, 60, side)
				filledBelowEachOther(t, theme, one, left == 0)
				markShows(t, theme, one)
				filledSideBySide(t, theme, drawn(t, theme, profile, 121, side))
			}
		}
	}
}

// The rows after the head are context, gone, came and added.
func filledBelowEachOther(t *testing.T, theme string, rows []uv.Line, unmoved bool) {
	t.Helper()
	if got := backgrounds(rows[1], 1, 60); len(got) != 1 || got[0] != "" {
		t.Errorf("%s: context is filled: %q", theme, got)
	}
	for y, line := range rows[2:] {
		if got := backgrounds(line, 1, 60); slices.Contains(got, "") {
			t.Errorf("%s: row %d is not filled over its width: %q", theme, y+2, got)
		}
	}
	if got := backgrounds(rows[2], 1, 60); unmoved && len(got) != 2 {
		t.Errorf("%s: what changed is not marked: %q", theme, got)
	}
}

// The row of a marked line keeps its mark, bold on the fill.
func markShows(t *testing.T, theme string, rows []uv.Line) {
	t.Helper()
	marked := func(c uv.Cell) bool {
		return c.Content == "*" && c.Style.Attrs&uv.AttrBold != 0 && c.Style.Bg != nil
	}
	if !slices.ContainsFunc(rows, func(l uv.Line) bool { return slices.ContainsFunc(l, marked) }) {
		t.Errorf("%s: no mark on the fill", theme)
	}
}

func filledSideBySide(t *testing.T, theme string, rows []uv.Line) {
	t.Helper()
	for y, line := range rows[2:] {
		for _, half := range [][2]int{{1, 60}, {61, 121}} {
			if got := backgrounds(line, half[0], half[1]); slices.Contains(got, "") {
				t.Errorf("%s: side by side row %d has a gap: %q", theme, y+2, got)
			}
		}
	}
}

func TestWithoutFillsTheTextHasTheColor(t *testing.T) {
	for _, profile := range []tui.ColorProfile{tui.ProfileANSI16, tui.ProfileMono} {
		rows := drawn(t, "terminal", profile, 60, nil)
		gone := rows[2]
		var at *uv.Cell
		for x := range gone {
			if gone[x].Content == "s" {
				at = &gone[x]
				break
			}
		}
		if at == nil || at.Style.Bg != nil || (at.Style.Fg != nil) != (profile == tui.ProfileANSI16) {
			t.Errorf("profile %d: %+v", profile, at)
		}
		var text strings.Builder
		for _, c := range gone {
			text.WriteString(c.Content)
		}
		if !strings.Contains(text.String(), "- ") {
			t.Errorf("profile %d: no sign in %q", profile, text.String())
		}
	}
}

func TestCompare(t *testing.T) {
	for _, c := range []struct{ a, b, inA, inB string }{
		{"sum += round(a * b)", "sum += a * b", "round(|)", ""},
		{"return sum", "return round(sum)", "", "round(|)"},
		{"x := 1", "y := 1", "x", "y"},
		{"  alpha", "  beta", "", ""},
		{"same", "same", "", ""},
		{strings.Repeat("a ", 1500), "a", "", ""},
	} {
		a, b := compare(c.a, c.b)
		cut := func(s string, spans []span) string {
			var out []string
			for _, p := range spans {
				out = append(out, s[p.start:p.end])
			}
			return strings.Join(out, "|")
		}
		if cut(c.a, a) != c.inA || cut(c.b, b) != c.inB {
			t.Errorf("%.20q, %q: %q and %q", c.a, c.b, cut(c.a, a), cut(c.b, b))
		}
	}
}
