package look

import (
	"fmt"
	"image/color"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// ownThemes are the themes made for qcrew.
func ownThemes() []tui.Theme {
	dark := ownColors{
		text: "#d5dce4", accent: "#5cc4d6", red: "#ef7d86",
		green: "#8fcf8a", yellow: "#e8c06a", cyan: "#6fd3c0", mauve: "#c9a2e8",
	}
	light := ownColors{
		text: "#28323c", accent: "#0f7488", red: "#c02f3d",
		green: "#2f7a34", yellow: "#93620a", cyan: "#12766a", mauve: "#8a45b0",
	}
	// The nearest indexes of these fall together or read badly, so they are picked.
	dark256 := ownColors{
		base: "234", panel: "235", surface: "236", selection: "238", border: "240", text: "253", dim: "248",
		accent: "80", red: "210", green: "114", yellow: "179", cyan: "79", mauve: "182",
		heat: [5]tui.Color{"236", "238", "65", "107", "114"}, more: [2]tui.Color{"110", "216"},
	}
	light256 := ownColors{
		base: "231", panel: "255", surface: "254", selection: "252", border: "250", text: "236", dim: "241",
		accent: "25", red: "160", green: "22", yellow: "94", cyan: "23", mauve: "91",
		heat: [5]tui.Color{"253", "151", "108", "65", "22"}, more: [2]tui.Color{"61", "130"},
	}
	theme := func(name string, base tui.Color, c, c256 ownColors) tui.Theme {
		return tui.Theme{Name: name, Profiles: map[tui.ColorProfile]tui.Palette{
			tui.ProfileTrueColor: c.on(base).palette(), tui.ProfileANSI256: c256.palette(),
		}}
	}
	return []tui.Theme{theme("qatlas dark", "#13171c", dark, dark256), theme("qatlas light", "#f7f8f9", light, light256)}
}

type ownColors struct {
	base, panel, surface, selection, border tui.Color
	text, dim                               tui.Color
	accent, red, green, yellow, cyan, mauve tui.Color
	heat                                    [5]tui.Color
	more                                    [2]tui.Color // categories beyond the colors above
}

// on mixes the fills, lines and dimmed text from the text and its ground.
func (c ownColors) on(base tui.Color) ownColors {
	c.base = base
	c.panel, c.surface, c.selection = mix(base, c.text, 4), mix(base, c.text, 9), mix(base, c.text, 20)
	c.border, c.dim = mix(base, c.text, 26), mix(base, c.text, 76)
	c.heat = [5]tui.Color{
		mix(base, c.text, 14), mix(base, c.green, 35), mix(base, c.green, 55), mix(base, c.green, 78), c.green,
	}
	c.more = [2]tui.Color{mix(c.mauve, c.accent, 50), mix(c.yellow, c.red, 50)}
	return c
}

func (c ownColors) palette() tui.Palette {
	return tui.Palette{
		Base: c.base, Panel: c.panel, Surface: c.surface, Selection: c.selection, Border: c.border, BorderFocus: c.accent,
		Text: c.text, TextDim: c.dim, Accent: c.accent, OK: c.green, Warn: c.yellow, Fail: c.red, Info: c.accent,
		SyntaxKey: c.accent, SyntaxString: c.green, SyntaxNumber: c.cyan, SyntaxComment: c.dim,
		SyntaxKeyword: c.mauve, SyntaxType: c.cyan, SyntaxFunction: c.yellow,
		Heat:  c.heat,
		Brand: [8]tui.Color{c.yellow, c.accent, c.green, c.cyan, c.mauve, c.red, c.more[0], c.more[1]},
	}
}

// mix lays percent of over on base.
func mix(base, over tui.Color, percent uint32) tui.Color {
	a := color.RGBAModel.Convert(colorOf(base)).(color.RGBA)
	b := color.RGBAModel.Convert(colorOf(over)).(color.RGBA)
	part := func(x, y uint8) uint32 { return (uint32(x)*(100-percent) + uint32(y)*percent + 50) / 100 }
	return tui.Color(fmt.Sprintf("#%02x%02x%02x", part(a.R, b.R), part(a.G, b.G), part(a.B, b.B)))
}
