package git

import (
	"strconv"
	"time"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// scroll is the part of a list on the screen, counted in entries of height
// lines each.
type scroll struct {
	top, rows    int // the first entry shown and how many fit
	lines, total int
	height       int
	y            int // the first line of the list in the area
}

// lay fits the list into the rest of g.
func (s *scroll) lay(g *page, total, height int) {
	s.y, s.lines, s.total, s.height = len(g.lines), g.room(), total, height
	s.rows = max(s.lines/height, 1)
	s.clamp()
}

func (s *scroll) clamp() { s.top = max(min(s.top, s.total-s.rows), 0) }

// by scrolls by entries.
func (s *scroll) by(n int) {
	s.top += n
	s.clamp()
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
	switch {
	case selected && focused:
		g.lines = append(g.lines, a.styles.Render(tui.StyleActiveRow, tui.Pad("> "+text, g.width)))
	case selected:
		g.lines = append(g.lines, "> "+text)
	default:
		g.lines = append(g.lines, "  "+text)
	}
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
