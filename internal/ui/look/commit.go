package look

import (
	"image/color"

	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// CommitStyles are those of the parts of a commit in a list. Text is what
// stands between them and the subject.
type CommitStyles struct {
	Text, Hash, Date, Author, Merge, Number uv.Style
	// Branch, Remote and Tag are fields with a fill of their own.
	Branch, Remote, Tag uv.Style
	// Colorless says that only the attributes tell the fields apart.
	Colorless bool
}

// Commit returns them for a line, on a selected one so that all still read.
func (t Theme) Commit(selected bool) CommitStyles {
	on := func(fg color.Color) uv.Style {
		s := uv.Style{Fg: fg}
		if !selected {
			return s
		}
		if s = t.OnSelected(s); fg != nil && s.Bg != nil {
			s.Fg = legible(fg, s.Bg)
		}
		return s
	}
	field := func(fg color.Color) uv.Style {
		s := uv.Style{Fg: fg, Bg: t.Button.Bg}
		switch {
		case s.Bg != nil:
			s.Fg = legible(fg, s.Bg)
		case !selected: // on a selected line, which is reversed, it stands out without
			s.Attrs = uv.AttrReverse
		}
		return s
	}
	out := CommitStyles{
		Text: on(nil), Hash: on(t.Element(tui.ElementOrange).Fg), Date: on(t.Quiet.Fg), Author: on(t.Element(tui.ElementViolet).Fg), Merge: on(t.Quiet.Fg),
		Number: on(t.Accent.Fg), Branch: field(t.Element(tui.ElementGreen).Fg), Remote: field(t.Quiet.Fg),
		Tag: field(t.Element(tui.ElementYellow).Fg), Colorless: t.Idle == nil,
	}
	switch {
	case t.Button.Bg == nil:
		out.Remote.Attrs |= uv.AttrFaint
	case same(out.Remote.Fg, out.Branch.Fg): // some of 256 colors fall together
		out.Remote.Attrs |= uv.AttrItalic
	}
	return out
}

// legible is fg, darker or lighter as far as it takes to read on bg.
func legible(fg, bg color.Color) color.Color {
	if _, slot := fg.(ansi.BasicColor); slot || fg == nil || bg == nil {
		return fg
	}
	var end color.Color = color.RGBA{A: 0xff}
	if white := (color.RGBA{0xff, 0xff, 0xff, 0xff}); contrast(white, bg) > contrast(end, bg) {
		end = white
	}
	_, indexed := fg.(ansi.IndexedColor)
	a, b := color.RGBAModel.Convert(fg).(color.RGBA), color.RGBAModel.Convert(end).(color.RGBA)
	for share := range 20 {
		part := func(x, y uint8) uint8 { return uint8((int(x)*(20-share) + int(y)*share) / 20) }
		var c color.Color = color.RGBA{part(a.R, b.R), part(a.G, b.G), part(a.B, b.B), 0xff}
		if indexed {
			c = ansi.Convert256(c)
		}
		if contrast(c, bg) >= minContrast {
			return c
		}
	}
	return end
}
