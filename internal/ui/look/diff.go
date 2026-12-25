package look

import (
	"image/color"
	"strconv"
	"sync"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The shares of red or green in the fill of a line and of what changed inside
// it. They shrink towards the least one where text would not read.
const (
	lineShare, leastLine = 0.18, 0.10
	wordShare, leastWord = 0.34, 0.26
	emptyShare           = 0.6
)

// DiffFill is the fill of a changed line and of what changed inside it.
type DiffFill struct{ Line, Word color.Color }

// Diff are the fills of a diff.
type Diff struct {
	Add, Del DiffFill
	Empty    color.Color // the missing side of a line
	Head     color.Color // the head of a hunk
	HeadText color.Color

	text    color.Color
	indexed bool
	on      sync.Map // [2]color.RGBA to color.Color
}

type diffKey struct {
	palette tui.Palette
	profile tui.ColorProfile
}

var diffs sync.Map // diffKey to *Diff

// DiffColors returns the fills for styles, nil where the terminal or the theme
// cannot show them.
func DiffColors(styles tui.Styles) *Diff { return diffColors(styles, nil) }

// diffColors takes text as the color of a theme that leaves it to the terminal.
// The first call for a palette decides.
func diffColors(styles tui.Styles, text color.Color) *Diff {
	p := styles.Palette()
	if styles.Profile() < tui.ProfileANSI256 || !known(p.Base) || !known(p.Surface) {
		return nil
	}
	key := diffKey{p, styles.Profile()}
	d, ok := diffs.Load(key)
	if !ok {
		d, _ = diffs.LoadOrStore(key, newDiff(p, styles.Profile() == tui.ProfileANSI256, text))
	}
	return d.(*Diff)
}

func newDiff(p tui.Palette, indexed bool, text color.Color) *Diff {
	base := colorOf(p.Base)
	if p.Text != "" {
		text = colorOf(p.Text)
	} else if text == nil {
		text = readable(p.Base, "")
	}
	d := &Diff{Head: colorOf(p.Surface), text: text, indexed: indexed}
	// The texts that read on the ground have to read on the fills too.
	var bound []color.Color
	if contrast(text, base) >= minContrast {
		bound = append(bound, text)
	}
	for _, c := range []tui.Color{p.TextDim, p.OK, p.Warn, p.Fail, p.SyntaxKey, p.SyntaxString,
		p.SyntaxNumber, p.SyntaxComment, p.SyntaxKeyword, p.SyntaxType, p.SyntaxFunction} {
		if known(c) && contrast(colorOf(c), base) >= minContrast {
			bound = append(bound, colorOf(c))
		}
	}
	fill := func(hue color.Color, green bool) DiffFill {
		if !indexed {
			return DiffFill{faded(base, hue, lineShare, leastLine, bound), faded(base, hue, wordShare, leastWord, bound)}
		}
		line := tintedLine(base, mixed(base, hue, lineShare), green, bound)
		return DiffFill{line, tintedWord(base, mixed(base, hue, wordShare), green, line)}
	}
	d.Add, d.Del = fill(colorOf(p.OK), true), fill(colorOf(p.Fail), false)
	d.Empty = d.quantize(mixed(base, d.Head, emptyShare))
	if same(d.Empty, base) {
		d.Empty = d.Head
	}
	d.HeadText = d.On(colorOf(p.Brand[3]), d.Head)
	return d
}

// faded is hue over base, as strong as the bound texts allow.
func faded(base, hue color.Color, share, least float64, bound []color.Color) color.Color {
	for ; ; share -= 0.01 {
		c := mixed(base, hue, share)
		if share <= least || worst(bound, c) >= minContrast {
			return c
		}
	}
}

// tintedLine is the color of the 256 clearly of the hue on which the bound
// texts read best, and of those the nearest to want.
func tintedLine(base, want color.Color, green bool, bound []color.Color) color.Color {
	var best color.Color
	bestReads, bestAway := 0.0, 0
	for _, c := range hued(green) {
		reads, away := min(worst(bound, c), minContrast), distance(c, want)
		if !same(c, base) && (best == nil || reads > bestReads || reads == bestReads && away < bestAway) {
			best, bestReads, bestAway = c, reads, away
		}
	}
	return best
}

// tintedWord is the color of the 256 nearest to want that is at least as
// saturated as line and leaves white text on a dark ground, black on a light
// one. Texts that do not read on it are changed by On.
func tintedWord(base, want color.Color, green bool, line color.Color) color.Color {
	end := color.Color(color.RGBA{A: 0xff})
	if white := (color.RGBA{0xff, 0xff, 0xff, 0xff}); contrast(white, base) > contrast(end, base) {
		end = white
	}
	var best color.Color
	for _, c := range hued(green) {
		if same(c, line) || same(c, base) || saturation(c, green) < saturation(line, green) || contrast(end, c) < minContrast {
			continue
		}
		if best == nil || distance(c, want) < distance(best, want) {
			best = c
		}
	}
	return best
}

// hued are the colors of the 256 that are clearly green, or red.
func hued(green bool) (out []color.Color) {
	for i := 16; i < 256; i++ {
		if c := lipgloss.Color(strconv.Itoa(i)); saturation(c, green) > 0 {
			out = append(out, c)
		}
	}
	return out
}

// saturation is how far green, or red, stands above the other channels.
func saturation(c color.Color, green bool) int {
	r, g, b, _ := c.RGBA()
	if green {
		r, g = g, r
	}
	return int(r>>8) - int(max(g, b)>>8)
}

// On is the text color fg on the fill bg: fg where it reads, else as little
// nearer to black or white as it takes. No color stands for the text color.
func (d *Diff) On(fg, bg color.Color) color.Color {
	if _, none := fg.(lipgloss.NoColor); none || fg == nil {
		if contrast(d.text, bg) >= minContrast {
			return lipgloss.NoColor{}
		}
		fg = d.text
	}
	key := [2]color.RGBA{color.RGBAModel.Convert(fg).(color.RGBA), color.RGBAModel.Convert(bg).(color.RGBA)}
	if c, ok := d.on.Load(key); ok {
		return c.(color.Color)
	}
	out := fg
	if contrast(fg, bg) < minContrast {
		var end color.Color = color.RGBA{A: 0xff}
		if white := (color.RGBA{0xff, 0xff, 0xff, 0xff}); contrast(white, bg) > contrast(end, bg) {
			end = white
		}
		out = end
		for share := 0.1; share < 1; share += 0.1 {
			if c := d.quantize(mixed(fg, end, share)); contrast(c, bg) >= minContrast {
				out = c
				break
			}
		}
		out = d.quantize(out)
	}
	d.on.Store(key, out)
	return out
}

// quantize is c as the terminal shows it.
func (d *Diff) quantize(c color.Color) color.Color {
	if !d.indexed {
		return c
	}
	var best color.Color
	for i := 16; i < 256; i++ {
		if x := lipgloss.Color(strconv.Itoa(i)); best == nil || distance(x, c) < distance(best, c) {
			best = x
		}
	}
	return best
}

// worst is the least contrast of the texts on bg.
func worst(texts []color.Color, bg color.Color) float64 {
	out := 21.0
	for _, t := range texts {
		out = min(out, contrast(t, bg))
	}
	return out
}

// mixed is the color share of the way from a to b.
func mixed(a, b color.Color, share float64) color.Color {
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	step := func(x, y uint32) uint8 {
		return uint8((float64(x>>8) + (float64(y>>8)-float64(x>>8))*share) + 0.5)
	}
	return color.RGBA{step(ar, br), step(ag, bg), step(ab, bb), 0xff}
}

func distance(a, b color.Color) (d int) {
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	for _, x := range [3]int{int(ar>>8) - int(br>>8), int(ag>>8) - int(bg>>8), int(ab>>8) - int(bb>>8)} {
		d += x * x
	}
	return d
}
