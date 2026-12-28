package files

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"
)

const (
	// boxStart and boxWidth are where the kit draws the box of an entry, with the space after it.
	boxStart, boxWidth = 2, 4
	// boxTarget starts the item of the target of a box.
	boxTarget = "\x00t"
)

// entries draws the browser. The kit puts a box before every entry and controls for a selection below, which Files
// shows in its head instead: the boxes only while selecting, the controls never.
func (a *Area) entries(p *place, width, height int) (string, []tui.Target) {
	boxes := p.selecting || p.count() > 0
	drawn := width
	if !boxes {
		drawn += boxWidth
	}
	// The controls of the selection take lines, which the list is given back.
	view, targets := p.browser.View(a.host.WithIcons(a.styles), drawn, height+a.controlLines(p, drawn))
	lines := strings.Split(view, "\n")
	first, targets := a.controls(lines, targets, width, height, p == a.at)
	if len(lines) > height {
		lines = lines[:height]
		targets = slices.DeleteFunc(targets, func(t tui.Target) bool { return t.Rect.Y >= height })
	}
	if !boxes {
		targets = unboxed(lines, targets, width, first)
	}
	if p == a.at {
		a.sayOnlyGit(p, lines, targets, width)
	}
	return strings.Join(lines, "\n"), targets
}

// controlLines is how many lines of the status line the controls of the selection fill alone.
func (a *Area) controlLines(p *place, width int) int {
	lines, x := 1, 2
	chips := []string{fmt.Sprintf("%d selected", p.count()), "range", "clear selection", "sort: name"}
	for i, chip := range chips {
		if x > 2 && x+3+len(chip) > width {
			lines, x = lines+1, 2
			if i == len(chips)-1 {
				return lines - 1 // the next control starts a line of its own
			}
		}
		if x > 2 {
			x += 3
		}
		x += len(chip)
	}
	return lines - 1
}

// pathLine draws the path of the folder for the head from a browser of its own, so that the one on the screen is
// not drawn a second time in another size, which would move its scroll position.
func (a *Area) pathLine(p *place, width int) (string, []tui.Target) {
	b := a.newBrowser(p.root, nil)
	b.Load(p.browser.Dir())
	view, targets := b.View(a.styles, width, 1)
	line, _, _ := strings.Cut(view, "\n")
	return line, slices.DeleteFunc(targets, func(t tui.Target) bool { return t.Rect.Y != 0 })
}

// controlsFrom is the first line of the status line, -1 if there is none.
func controlsFrom(targets []tui.Target) int {
	first := -1
	for _, t := range targets {
		if t.Action != keyRange {
			continue
		}
		if first = t.Rect.Y; t.Rect.X == 2 {
			first-- // the count before it has its own line
		}
	}
	return first
}

// controls writes the status line anew, without the controls of the selection and with git with that for .git, at
// the bottom of height lines. It returns its first line, len(lines) if there is none.
func (a *Area) controls(lines []string, targets []tui.Target, width, height int, git bool) (int, []tui.Target) {
	first := controlsFrom(targets)
	if first < 0 {
		return len(lines), targets
	}
	var out, chips []tui.Target
	for _, t := range targets {
		switch {
		case t.Rect.Y < first:
			out = append(out, t)
		case t.Action != keyRange && t.Action != keyUnselect:
			chips = append(chips, t)
		}
	}
	drawn := lines
	if git {
		drawn, chips = a.withGit(lines, chips)
	}
	text, chips := a.wrapped(drawn, chips, width, len(lines)-first)
	// The status line stays at the bottom.
	gap := max(min(len(lines), height)-first-len(text), 0)
	clear(lines[first:])
	copy(lines[first+gap:], text)
	return first, append(out, tui.OffsetTargets(chips, 0, first+gap)...)
}

// wrapped puts the controls the targets point to into at most rows lines, and moves their targets along.
func (a *Area) wrapped(lines []string, targets []tui.Target, width, rows int) (text []string, out []tui.Target) {
	sep := a.styles.Glyph(tui.GlyphKeySeparator)
	x := 0
	for _, t := range targets {
		chip := ansi.Cut(lines[t.Rect.Y], t.Rect.X, t.Rect.X+t.Rect.Width)
		w := lipgloss.Width(chip)
		if len(text) == 0 || x+lipgloss.Width(sep)+w > width {
			if len(text) == rows {
				break
			}
			text, x = append(text, "  "), 2
		} else {
			text[len(text)-1] += sep
			x += lipgloss.Width(sep)
		}
		text[len(text)-1] += chip
		t.Rect.X, t.Rect.Y = x, len(text)-1
		out = append(out, t)
		x += w
	}
	return text, out
}

// unboxed cuts the cells of the boxes out of lines drawn boxWidth wider than the area.
func unboxed(lines []string, targets []tui.Target, width, controls int) []tui.Target {
	typed := map[int]bool{} // the line of the filter
	for _, t := range targets {
		typed[t.Rect.Y] = typed[t.Rect.Y] || t.Action == tui.ActionSearch && t.Item == ""
	}
	for y, line := range lines {
		switch cell := ansi.Strip(ansi.Cut(line, boxStart, boxStart+boxWidth)); {
		case typed[y] || y >= controls:
		case strings.TrimSpace(cell) == "" || cell == "[ ] " || cell == "[x] ":
			line = ansi.Cut(line, 0, boxStart) + ansi.Cut(line, boxStart+boxWidth, width+boxWidth)
		}
		lines[y] = ansi.Truncate(line, width, "")
	}
	var out []tui.Target
	for _, t := range targets {
		if strings.HasPrefix(t.Item, boxTarget) {
			continue
		}
		if t.Rect.X >= boxStart+boxWidth {
			t.Rect.X -= boxWidth
		}
		t.Rect.Width = min(t.Rect.Width, width-t.Rect.X)
		out = append(out, t)
	}
	return out
}
