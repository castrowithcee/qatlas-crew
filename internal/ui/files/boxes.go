package files

import (
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// boxStart and boxWidth are where the kit draws the box of an entry, with the space after it.
	boxStart, boxWidth = 2, 4
	// boxTarget starts the item of the target of a box.
	boxTarget = "\x00t"
)

// entries draws the browser. The kit puts a box before every entry and controls for a selection below, which Files
// shows in its head instead: the boxes only while selecting, the controls never. The options are a bar of Files.
func (a *Area) entries(p *place, width, height int) (string, []tui.Target) {
	boxes := p.selecting || p.count() > 0
	drawn := width
	if !boxes {
		drawn += boxWidth
	}
	// The status line of the kit takes more lines than the bar, which the list is given back.
	bar, buttons := look.Toolbar(width, a.options(p))
	spare := max(statusLines(p, drawn)-len(bar), 0)
	// The frame of the search field ends where the area does, so it comes from a drawing of that width. That one goes
	// first, so that the list keeps the place of the other.
	var narrow string
	var narrowTargets []tui.Target
	if !boxes {
		narrow, narrowTargets = p.browser.View(a.host.WithIcons(a.styles), width, height+spare)
	}
	view, targets := p.browser.View(a.host.WithIcons(a.styles), drawn, height+spare)
	lines := strings.Split(view, "\n")
	first := controlsFrom(targets)
	if first < 0 {
		first = len(lines)
	}
	var controls []tui.Target
	targets = slices.DeleteFunc(targets, func(t tui.Target) bool {
		if t.Rect.Y >= first {
			controls = append(controls, t)
		}
		return t.Rect.Y >= first
	})
	if !boxes {
		targets = unboxed(lines, targets, width, first)
		targets = fitSearch(lines, targets, strings.Split(narrow, "\n"), narrowTargets)
	}
	if len(controls) > 0 {
		controls = append(controls, tui.Target{Zone: controls[0].Zone, Action: keyGit, Tip: "Show or hide .git"})
		from := max(min(len(lines), height)-len(bar), first) // the bar stays at the bottom
		lines = slices.Concat(lines[:first], make([]string, from-first), bar)
		controls = tui.OffsetTargets(placed(controls, buttons), 0, from)
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	targets = slices.DeleteFunc(append(targets, controls...), func(t tui.Target) bool { return t.Rect.Y >= height })
	dressArchives(p, lines, targets, a.styles.Glyph(tui.GlyphExpanded))
	if p == a.at {
		a.sayOnlyGit(p, lines, targets, width)
	}
	return strings.Join(lines, "\n"), targets
}

// fitSearch puts the rows of the search field of the narrow drawing, and the targets on them, in place of those of
// lines, which is wider than the area.
func fitSearch(lines []string, targets []tui.Target, narrow []string, narrowTargets []tui.Target) []tui.Target {
	i := slices.IndexFunc(narrowTargets, func(t tui.Target) bool {
		return t.Action == tui.ActionSearch && t.Item == "" && t.Zone == tui.ZoneRows
	})
	if i < 0 {
		return targets
	}
	top, end := narrowTargets[i].Rect.Y, narrowTargets[i].Rect.Y+narrowTargets[i].Rect.Height
	inSearch := func(t tui.Target) bool { return t.Rect.Y >= top && t.Rect.Y+t.Rect.Height <= end }
	copy(lines[top:min(end, len(lines))], narrow[top:])
	targets = slices.DeleteFunc(targets, inSearch)
	for _, t := range narrowTargets {
		if inSearch(t) {
			targets = append(targets, t)
		}
	}
	return targets
}

// options are the switches of the browser with their state. The ID of each is its action of the kit, but for .git.
func (a *Area) options(p *place) []look.Action {
	b := p.browser
	var out []look.Action
	add := func(id tui.ActionID, label string, on bool) {
		out = append(out, look.Action{ID: string(id), Label: label, Active: on})
	}
	if sort := b.Sort(); sort.By != tui.FileSortNone && !b.Searching() {
		by := map[tui.FileSortBy]string{tui.FileSortName: "name", tui.FileSortSize: "size",
			tui.FileSortModified: "date", tui.FileSortType: "type"}
		add(keySort, "Sort: "+by[sort.By], false)
		way := "Ascending"
		if sort.Descending {
			way = "Descending"
		}
		add(keyReverse, way, false)
		add(keyDirsFirst, "Folders first", sort.DirsFirst)
	}
	add(keyHidden, "Hidden", b.ShowsHidden())
	if p == a.at { // choosing a folder to move to keeps to the setting
		add(keyGit, ".git", p.git)
	}
	add(keyColumns, "Columns", false)
	return look.Iconed(a.iconStyles(), out)
}

// statusLines is how many lines the status line of the kit fills.
func statusLines(p *place, width int) int {
	chips := []string{fmt.Sprintf("%d selected", p.count()), "range", "clear selection"}
	if sort := p.browser.Sort(); sort.By != tui.FileSortNone && !p.browser.Searching() {
		way := "ascending"
		if sort.Descending {
			way = "descending"
		}
		chips = append(chips, "sort: name", "^ "+way, "[x] folders first") // the other orders are as long
	}
	lines, x := 1, 2
	for _, chip := range append(chips, "[x] hidden entries", "columns") {
		if x > 2 && x+3+len(chip) > width {
			lines, x = lines+1, 2
		}
		if x > 2 {
			x += 3
		}
		x += len(chip)
	}
	return lines
}

// placed gives the controls of the kit the places of the buttons that stand for them.
func placed(controls, buttons []tui.Target) (out []tui.Target) {
	for _, b := range buttons {
		id, _ := look.ActionClicked(tui.MouseResult{Item: b.Item})
		if i := slices.IndexFunc(controls, func(c tui.Target) bool { return string(c.Action) == id }); i >= 0 {
			c := controls[i]
			c.Rect = b.Rect
			out = append(out, c)
		}
	}
	return out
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
