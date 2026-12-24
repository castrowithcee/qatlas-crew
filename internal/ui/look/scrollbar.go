package look

import "github.com/castrowithcee/qatlas-kit/tui"

// Scrollbar is the bar beside a list of Total lines, of which Height show from Top on.
type Scrollbar struct{ Total, Height, Top int }

// Shown reports that not all lines fit.
func (b Scrollbar) Shown() bool { return b.Height > 0 && b.Total > b.Height }

// thumb is where the thumb is and how long.
func (b Scrollbar) thumb() (from, size int) {
	if !b.Shown() {
		return 0, 0
	}
	size = max(b.Height*b.Height/b.Total, 1)
	hidden := b.Total - b.Height
	return (b.Top*(b.Height-size) + hidden/2) / hidden, size
}

// Cell is what the bar shows in row y, drawn as the bars of the kit are.
func (b Scrollbar) Cell(styles tui.Styles, y int) string {
	from, size := b.thumb()
	if y < from || y >= from+size {
		return styles.Render(tui.StyleBorder, styles.Glyph(tui.GlyphScrollTrack))
	}
	thumb := tui.StyleHint
	if styles.Render(thumb, "x") == styles.Render(tui.StyleBorder, "x") {
		thumb = tui.StyleText
	}
	return styles.Render(thumb, styles.Glyph(tui.GlyphScrollThumb))
}

// TopAt is the first line to show when the thumb is taken to row y.
func (b Scrollbar) TopAt(y int) int {
	_, size := b.thumb()
	room := b.Height - size
	if !b.Shown() || room <= 0 {
		return b.Top
	}
	return (min(max(y-size/2, 0), room)*(b.Total-b.Height) + room/2) / room
}
