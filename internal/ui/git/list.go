package git

import (
	"strconv"
	"time"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// scroll is the part of a list on the screen, counted in entries of height
// lines each.
type scroll struct {
	top, rows    int // the first entry shown and how many fit
	lines, total int
	height       int
	y            int // the first line of the list in the area
}

// bar is the scroll bar of the list, counted in lines. Its end is where the
// last entry is in sight.
func (s scroll) bar() look.Scrollbar {
	if s.total <= s.rows {
		return look.Scrollbar{}
	}
	return look.Scrollbar{
		Total: (s.total-s.rows)*s.height + s.lines, Height: s.lines, Top: s.top * s.height,
	}
}

// lay fits the list into the rest of g.
func (s *scroll) lay(g *page, total, height int) {
	s.y, s.lines, s.total, s.height = len(g.lines), g.room(), total, height
	s.rows = max(s.lines/height, 1)
	s.clamp()
}

func (s *scroll) clamp() { s.top = max(min(s.top, s.total-s.rows), 0) }

// entries draws the entries of s with draw, beside the scroll bar where not all
// fit. moved hears where the bar takes the list.
func (g *page) entries(styles tui.Styles, s *scroll, draw func(), moved func()) {
	bar := s.bar()
	if !bar.Shown() {
		draw()
		return
	}
	g.width--
	draw()
	for y := range bar.Height {
		i := s.y + y
		if i == len(g.lines) {
			g.lines = append(g.lines, "")
		}
		g.lines[i] = tui.Pad(g.lines[i], g.width) + bar.Cell(styles, y)
	}
	g.bars = append(g.bars, ui.Bar{X: g.width, Y: s.y, Scrollbar: bar, Move: func(top int) {
		s.top = (top + s.height/2) / s.height
		s.clamp()
		moved()
	}})
	g.width++
}

// by scrolls by entries.
func (s *scroll) by(n int) {
	s.top += n
	s.clamp()
}

// wheel scrolls by steps of the wheel, each about as many lines as in any other list.
func (s *scroll) wheel(steps int) {
	s.by(steps * ((tui.WheelTextLines + max(s.height, 1) - 1) / max(s.height, 1)))
}

// bring reveals the selected entry i and reports whether the wheel had taken it out of view. A key or button that
// acts on it then does nothing else.
func (s *scroll) bring(i int) bool {
	if i < 0 || i >= s.total || s.rows == 0 || i >= s.top && i < s.top+s.rows {
		return false
	}
	s.reveal(i)
	return true
}

// reveal scrolls so that entry i shows.
func (s *scroll) reveal(i int) {
	s.top = max(min(s.top, i), i-max(s.rows, 1)+1, 0)
}

// at is the entry on line y of the area.
func (s *scroll) at(y int) (int, bool) {
	if s.height == 0 || y < s.y || y >= s.y+s.lines {
		return 0, false
	}
	i := s.top + (y-s.y)/s.height
	return i, i < s.total
}

// step reads the keys that move in a list of which rows lines show.
func step(key string, rows, total int) (by int, ok bool) {
	switch key {
	case "up", "k":
		return -1, true
	case "down", "j":
		return 1, true
	case "pgup":
		return -max(rows-1, 1), true
	case "pgdown":
		return max(rows-1, 1), true
	case "home":
		return -total, true
	case "end":
		return total, true
	}
	return 0, false
}

// row draws an entry of a list, marked if it is the selected one.
func (a *Area) row(g *page, text string, selected, focused bool) {
	text = a.styles.Truncate(text, max(g.width-2, 0))
	if selected {
		g.lines = append(g.lines, look.Row("  "+text, g.width, focused))
		return
	}
	g.lines = append(g.lines, "  "+text)
}

// date is the day of a time of the server, which is in milliseconds.
func (a *Area) date(ms int64) string { return time.UnixMilli(ms).In(a.zone).Format("2006-01-02") }

// age is how long ago a time was, roughly.
func (a *Area) age(ms int64) string {
	d := max(a.now().Sub(time.UnixMilli(ms)), 0)
	const day = 24 * time.Hour
	switch {
	case d < time.Hour:
		return strconv.Itoa(int(d/time.Minute)) + "m"
	case d < day:
		return strconv.Itoa(int(d/time.Hour)) + "h"
	case d < 60*day:
		return strconv.Itoa(int(d/day)) + "d"
	case d < 730*day:
		return strconv.Itoa(int(d/(30*day))) + "mo"
	}
	return strconv.Itoa(int(d/(365*day))) + "y"
}
