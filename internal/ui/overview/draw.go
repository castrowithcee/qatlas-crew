package overview

import (
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// line is one line of the area before it is cut to the screen.
type line struct {
	text  string
	style tui.TextStyle
	item  int // the openable item it belongs to, -1 for none
	head  bool
}

// sheet collects the lines and the items of a drawing.
type sheet struct {
	lines []line
	items []string // the repository each item opens
	trees []string // the worktree an item stands for, empty for a repository
}

func (s *sheet) add(style tui.TextStyle, item int, text string) {
	s.lines = append(s.lines, line{text: text, style: style, item: item})
}

// item starts an openable item with its first line.
func (s *sheet) item(style tui.TextStyle, repo, text string) int {
	s.items, s.trees = append(s.items, repo), append(s.trees, "")
	s.add(style, len(s.items)-1, text)
	s.lines[len(s.lines)-1].head = true
	return len(s.items) - 1
}

// View implements ui.Area.
func (a *Area) View(width, height int, focused bool) (string, *tea.Cursor) {
	s := &sheet{}
	a.width = width
	if p := a.at; p != nil {
		a.agents(s, p)
		a.repoLines(s, p)
	}
	a.items, a.trees = s.items, s.trees
	return a.cut(s, width, height, focused), nil
}

// cut draws the lines that fit, from the scroll position on.
func (a *Area) cut(s *sheet, width, height int, focused bool) string {
	a.owners = a.owners[:0]
	p := a.at
	if p == nil {
		return ""
	}
	p.sel = max(min(p.sel, len(s.items)-1), 0)
	if p.reveal {
		p.reveal = false
		first := slices.IndexFunc(s.lines, func(l line) bool { return l.head && l.item == p.sel })
		last := first
		for last+1 < len(s.lines) && s.lines[last+1].item == p.sel && !s.lines[last+1].head {
			last++
		}
		p.top = min(max(p.top, last-height+1), first)
	}
	p.top = max(min(p.top, len(s.lines)-height), 0)
	var out []string
	for _, l := range s.lines[p.top:min(p.top+height, len(s.lines))] {
		a.owners = append(a.owners, l.item)
		mark := "  "
		if l.head && l.item == p.sel {
			mark = "> "
		}
		text := a.styles.Truncate(mark+tui.Escape(l.text), width)
		switch {
		case l.head && l.item == p.sel && focused:
			out = append(out, a.styles.Render(tui.StyleActiveRow, tui.Pad(text, width)))
		default:
			out = append(out, a.styles.Render(l.style, text))
		}
	}
	return strings.Join(out, "\n")
}

var statusStyles = map[string]tui.TextStyle{
	api.AgentBlocked: tui.StyleFail, api.AgentWorking: tui.StyleWarn,
	api.AgentDone: tui.StyleOK, api.AgentIdle: tui.StyleHint,
}

// agents lists the agents that run in the space, or in the worktree group that stands for it.
func (a *Area) agents(s *sheet, p *place) {
	s.add(tui.StyleTitle, -1, "Agents")
	n := 0
	for _, sp := range a.client.Spaces() {
		for _, t := range sp.Tabs {
			if sp.ID != p.space && t.Group != p.space {
				continue
			}
			for _, id := range t.PaneIDs() {
				info := a.client.Pane(id)
				if info.Agent == "" {
					continue
				}
				n++
				text := info.Agent + " " + info.AgentStatus
				if info.Title != "" {
					text += " · " + info.Title
				}
				s.add(statusStyles[info.AgentStatus], -1, text)
			}
		}
	}
	if n == 0 {
		s.add(tui.StyleHint, -1, "No agents running.")
	}
}

func (a *Area) repoLines(s *sheet, p *place) {
	switch {
	case p.err != "":
		s.add(tui.StyleWarn, -1, "Could not read the repositories: "+p.err)
	case !p.known:
		s.add(tui.StyleHint, -1, "Loading…")
	case len(p.repos) == 0:
		s.add(tui.StyleHint, -1, "No repository here.")
	}
	// A linked working tree inside the space shows under its repository.
	under := map[string]bool{}
	for _, r := range p.rows {
		if r.data == nil {
			continue
		}
		for _, w := range r.data.Worktrees {
			if w.Inside {
				under[w.Repo] = true
			}
		}
	}
	for _, repo := range p.repos {
		if !under[repo] {
			s.add(tui.StyleHint, -1, "")
			a.repo(s, p, repo)
		}
	}
}

// repo draws one repository. More about it is one more line here.
func (a *Area) repo(s *sheet, p *place, repo string) {
	name := look.RepoName(p.root, repo)
	r := p.rows[repo]
	if r != nil && r.data != nil && r.data.Linked {
		name += " (worktree)"
	}
	i := s.item(tui.StyleTitle, repo, name)
	switch {
	case r != nil && r.err != "":
		s.add(tui.StyleWarn, i, "Could not read: "+r.err)
		return
	case r == nil || r.data == nil:
		s.add(tui.StyleHint, i, "Loading…")
		return
	}
	d := r.data
	s.add(tui.StyleKey, i, standing(d.Tree))
	if !d.Tree.Unborn {
		s.add(tui.StyleHint, i, count(d.Commits, "commit", "commits")+" · "+count(d.Branches, "branch", "branches"))
	}
	if r.head() != "" {
		s.add(tui.StyleHint, i, codeLine(r, a.width-2)) // 2 for the mark
	}
	for _, c := range d.Recent {
		s.add(tui.StyleHint, i, c.ID[:min(len(c.ID), 7)]+" "+a.age(c.When)+" "+c.Subject)
	}
	for _, w := range d.Worktrees {
		open := repo
		if w.Inside {
			open = w.Repo
		}
		text := "worktree " + look.BaseName(w.Path) + " · " + standing(w.Tree)
		if w.Error != "" {
			text = "worktree " + look.BaseName(w.Path) + " · could not read: " + w.Error
		}
		s.trees[s.item(tui.StyleKey, open, text)] = w.Path
	}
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
