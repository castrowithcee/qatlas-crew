package overview

import (
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// View implements ui.Area.
func (a *Area) View(width, height int, focused bool) (string, *tea.Cursor) {
	a.styles = look.Styles() // the theme may have changed
	a.width, a.height, a.paged, a.backed, a.bodyY = width, height, false, false, 0
	a.items, a.hits, a.spots, a.keys, a.bar = nil, a.hits[:0], a.spots[:0], a.keys[:0], look.Scrollbar{}
	a.limits = a.limits[:0]
	a.large = false
	p := a.at
	if p == nil {
		return "", nil
	}
	if p.large != nil {
		a.large = true
		return a.largePage(p, width, height, focused), nil
	}
	if repo, ok := p.single(); ok {
		return a.page(p, repo, width, height, focused), nil
	}
	if p.detail && slices.Contains(p.repos, p.opened) {
		a.backed = true
		return a.page(p, p.opened, width, height, focused), nil
	}
	p.detail = false
	return a.list(p, width, height, focused)
}

// standing is how a working tree stands, on one line.
func standing(t api.OverviewTree) string {
	branch := t.Branch
	if t.Detached {
		branch = "detached at " + t.Branch
	}
	changes := "clean"
	if t.Changes > 0 {
		changes = count(t.Changes, "change", "changes")
	}
	return branch + " · " + changes + " · " + compared(t)
}

// compared is how the branch stands against its upstream.
func compared(t api.OverviewTree) string {
	var parts []string
	switch {
	case t.Unborn:
		return "no commits yet"
	case t.Upstream == "":
		return "no upstream"
	case t.Gone:
		return "upstream gone"
	}
	if t.Ahead > 0 {
		parts = append(parts, "ahead "+strconv.Itoa(t.Ahead))
	}
	if t.Behind > 0 {
		parts = append(parts, "behind "+strconv.Itoa(t.Behind))
	}
	if parts == nil {
		return "up to date"
	}
	return strings.Join(parts, ", ")
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// age is how long ago a time of the server was, roughly, which is in milliseconds.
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
