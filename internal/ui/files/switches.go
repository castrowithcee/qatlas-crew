package files

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
)

// isGit reports that name is that of a repository's own folder, or of the file in its place in a worktree.
func isGit(name string) bool { return strings.EqualFold(name, ".git") }

// visible are the entries of a folder that may show, .git only with git.
func visible(in []api.FileEntry, git bool) []api.FileEntry {
	if git {
		return in
	}
	return slices.DeleteFunc(slices.Clone(in), func(e api.FileEntry) bool { return isGit(e.Name) })
}

func (a *Area) switches() config.FileSwitches {
	if a.Switches != nil {
		return a.Switches()
	}
	return a.own
}

func (a *Area) startHidden() tui.FileHidden {
	if a.switches().ShowHidden {
		return tui.FileHiddenShown
	}
	return tui.FileHiddenOff
}

// switching is the browser whose control of the hidden entries the user can reach, nil for none.
func (a *Area) switching() *tui.FileBrowser {
	if a.at.pick != nil {
		return a.at.pick.browser
	}
	return a.at.browser
}

// follows brings the browsers to the switches, which may have changed elsewhere. What was selected may be gone
// from sight then, so nothing stays selected.
func (a *Area) follows() {
	p, now := a.at, a.switches()
	if b := a.switching(); b != nil && b.ShowsHidden() != now.ShowHidden {
		b.Act(keyHidden)
		p.unselect()
	}
	if p.pick != nil && p.browser != nil && p.browser.ShowsHidden() != now.ShowHidden {
		p.browser.Act(keyHidden)
		p.unselect()
	}
	if p.git != now.ShowGit {
		p.git = now.ShowGit
		p.unselect()
		a.apply(p)
	}
}

// keepHidden returns what saves the switch of the hidden entries if the user turned it in b meanwhile.
func (a *Area) keepHidden(b *tui.FileBrowser) func() {
	was := b != nil && b.ShowsHidden()
	return func() {
		if b == nil || b != a.switching() || b.ShowsHidden() == was {
			return
		}
		a.own.ShowHidden = !was
		a.save("files_show_hidden", !was)
	}
}

func (a *Area) toggleGit(p *place) {
	on := !a.switches().ShowGit
	a.own.ShowGit = on
	a.save("files_show_git", on)
	a.follows()
}

func (a *Area) save(key string, value bool) {
	if a.host == nil {
		return
	}
	if problem := a.host.SaveSetting(key, value); problem != "" {
		a.tell(a.at, problem)
	}
}

// withGit adds the control for .git after that of the hidden entries, whose text it appends to a copy of lines.
func (a *Area) withGit(lines []string, chips []tui.Target) ([]string, []tui.Target) {
	i := slices.IndexFunc(chips, func(t tui.Target) bool { return t.Action == keyHidden })
	if i < 0 {
		return lines, chips
	}
	text := a.styles.TickBox(a.switches().ShowGit) + " .git"
	chip := tui.Target{Zone: chips[i].Zone, Item: chips[i].Item, Action: keyGit, Tip: "Show or hide .git",
		Rect: tui.Rect{Y: len(lines), Width: lipgloss.Width(text), Height: 1}}
	return append(slices.Clip(lines), text), slices.Insert(chips, i+1, chip)
}

// onlyGit reports that all a folder holds is the .git that is kept back.
func (p *place) onlyGit(l *listing) bool {
	return !p.git && !l.loading && l.failed == "" && len(l.entries) > 0 &&
		!slices.ContainsFunc(l.entries, func(e api.FileEntry) bool { return !isGit(e.Name) })
}

// sayOnlyGit replaces the sentence of the kit that such a folder is empty.
func (a *Area) sayOnlyGit(p *place, lines []string, targets []tui.Target, width int) {
	say := "Only .git here. Turn on .git below."
	if !a.switches().ShowHidden {
		say = "Only .git here. Turn on hidden entries and .git."
	}
	replace := func(y int) {
		lines[y] = ansi.Truncate(strings.Replace(lines[y], a.text.Lookup(tui.TextFileEmpty), say, 1), width, "") // which cuts the padding of the row
	}
	if p.onlyGit(&p.list) {
		for y := range lines {
			replace(y)
		}
		return
	}
	for key, l := range p.below {
		if !p.open[key] || !p.onlyGit(l) {
			continue
		}
		note := noteRow + p.rowOf(key)
		for _, t := range targets {
			if t.Item == note && t.Rect.Y >= 0 && t.Rect.Y < len(lines) {
				replace(t.Rect.Y)
				break
			}
		}
	}
}
