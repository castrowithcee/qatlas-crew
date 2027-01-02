package files

import (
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
	// optionTarget is the item of the buttons of the options, whose Action is that of the kit.
	optionTarget = "option"
	// leastEntries are the rows the entries keep before their options give way: titles, rule and three entries.
	leastEntries = 5
)

// entries draws the browser with the bar of its options below the path line. The kit puts a box before every entry,
// which shows only while selecting.
func (a *Area) entries(p *place, width, height int) (string, []tui.Target) {
	bar, buttons := a.optionBar(p, width, height)
	inner := height - len(bar)
	var view string
	var targets []tui.Target
	if p.selecting || p.count() > 0 || p.choosing() { // the columns have boxes of their own
		view, targets = p.browser.View(a.host.WithIcons(a.styles), width, inner)
	} else {
		view, targets = a.unboxed(p, width, inner)
	}
	lines := strings.Split(view, "\n")
	dressArchives(p, lines, targets, a.styles.Glyph(tui.GlyphExpanded))
	if p == a.at {
		a.sayOnlyGit(p, lines, targets, width)
		targets = append(targets, a.dressLarge(p, lines, targets)...)
	}
	for i := range targets {
		if targets[i].Rect.Y > 0 {
			targets[i].Rect.Y += len(bar)
		}
	}
	return strings.Join(slices.Insert(lines, 1, bar...), "\n"), append(targets, tui.OffsetTargets(buttons, 0, 1)...)
}

// optionBar draws the options of the browser as buttons. In little height it gives way to the entries.
func (a *Area) optionBar(p *place, width, height int) ([]string, []tui.Target) {
	options := a.options(p)
	lines, targets := look.Toolbar(width, options)
	lines = lines[:max(min(len(lines), height-1-leastEntries), 0)]
	a.optionNames = map[tui.ActionID]string{}
	for i := range targets { // one for each option, in their order
		t, o := &targets[i], options[i]
		t.Item, t.Action = optionTarget, tui.ActionID(o.ID)
		t.Tip, t.TipKey = o.Desc, o.Key
		a.optionNames[t.Action] = o.Label
	}
	return lines, slices.DeleteFunc(targets, func(t tui.Target) bool { return t.Rect.Y >= len(lines) })
}

// clickBrowser is Click of the browser that also takes the buttons of its options.
func clickBrowser(b *tui.FileBrowser, r tui.MouseResult) tui.FileResult {
	if r.Item == optionTarget {
		res, _ := b.ActOption(r.Action)
		return res
	}
	res, _ := b.Click(r)
	return res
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

// options are the switches of the browser with their state, none while the columns are chosen. The ID of each is its
// action of the kit, but for .git.
func (a *Area) options(p *place) []look.Action {
	if p.choosing() {
		return nil
	}
	b := p.browser
	by := map[tui.FileSortBy]string{tui.FileSortName: "name", tui.FileSortSize: "size",
		tui.FileSortModified: "date", tui.FileSortType: "type"}
	var out []look.Action
	add := func(id tui.ActionID, label, desc string, on bool) {
		out = append(out, look.Action{ID: string(id), Key: a.keys.Label(id), Label: label, Desc: desc, Active: on})
	}
	for _, o := range b.Options() {
		switch o.Action {
		case keySort:
			add(o.Action, "Sort: "+by[b.Sort().By], "By the next of name, size, date and type", false)
		case keyReverse:
			way := "Ascending"
			if b.Sort().Descending {
				way = "Descending"
			}
			add(o.Action, way, "Turn the order around", false)
		case keyDirsFirst:
			add(o.Action, "Folders first", "Before the files, or among them", o.On)
		case keyHidden:
			add(o.Action, "Hidden", "Entries whose name starts with a dot", o.On)
			if p == a.at { // choosing a folder to move to keeps to the setting
				out = append(out, look.Action{ID: string(keyGit), Label: ".git",
					Desc: "The data of a repository, while hidden entries show", Active: p.git})
			}
		case keyColumns:
			add(o.Action, "Columns", "Choose what shows beside the name", false)
		}
	}
	return look.Iconed(a.iconStyles(), out)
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

// unboxed draws the browser without the boxes: wider than the area, with their cells cut out.
func (a *Area) unboxed(p *place, width, height int) (string, []tui.Target) {
	styles := a.host.WithIcons(a.styles)
	// The frame of the search field ends where the area does, so it comes from a drawing of that width. That one goes
	// first, so that the list keeps the place of the other.
	narrow, narrowTargets := p.browser.View(styles, width, height)
	view, targets := p.browser.View(styles, width+boxWidth, height)
	lines := strings.Split(view, "\n")
	targets = cutBoxes(lines, targets, width)
	targets = fitSearch(lines, targets, strings.Split(narrow, "\n"), narrowTargets)
	return strings.Join(lines, "\n"), targets
}

// cutBoxes cuts the cells of the boxes out of lines drawn boxWidth wider than the area.
func cutBoxes(lines []string, targets []tui.Target, width int) []tui.Target {
	typed := map[int]bool{} // the line of the filter
	for _, t := range targets {
		typed[t.Rect.Y] = typed[t.Rect.Y] || t.Action == tui.ActionSearch && t.Item == ""
	}
	for y, line := range lines {
		switch cell := ansi.Strip(ansi.Cut(line, boxStart, boxStart+boxWidth)); {
		case typed[y]:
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
