package git

import (
	"strconv"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The keys of the bar that no list knows.
const (
	keyRepo    = "r"
	keyCurrent = "b"
	keyDrop    = "ctrl+d"
	keyMenu    = "m"
)

// What the menus of the views do besides their own actions.
const (
	buttonBack    = "back"
	buttonNext    = "next"
	buttonSplit   = "split"
	buttonActions = "actions"
)

// keyList collects the entries of the bar.
type keyList []look.Action

func (l *keyList) add(key, label string) { *l = append(*l, look.Action{Key: key, Label: label}) }

// barActions are the entries of the bar for what is on the screen: only what applies there.
func (a *Area) barActions(width int) []look.Action {
	p, v := a.at, a.current()
	switch {
	case p == nil || v == nil:
		return nil
	case p.job != nil:
		return p.job.actions()
	}
	out := v.actions(width)
	if v.typing() {
		return out
	}
	for i, other := range p.views {
		if i != p.view {
			out = append(out, look.Action{Key: strconv.Itoa(i + 1), Label: other.name()})
		}
	}
	if len(p.repos) > 1 {
		out = append(out, look.Action{Key: keyRepo, Label: "Repo"})
	}
	return out
}

func (j *job) actions() (out []look.Action) {
	switch {
	case !j.running:
		out = []look.Action{{Key: "esc", Label: "Close"}}
	case j.id != "":
		out = []look.Action{{Key: "c", Label: "Cancel"}}
	}
	return out
}

// listWidth is the width of the list beside the diff.
func listWidth(width int) int { return min(max(width*2/5, minList), maxList) }

// diffActions are what the diff in width cells offers, to move in it and to turn it.
func (p *pane) diffActions(width int) (out keyList) {
	p.diff.Arrange(width)
	if p.diff.Empty() {
		return nil
	}
	out.add("n", "Next change")
	if p.diff.CanSplit() {
		label := "Side by side"
		if p.diff.Split() {
			label = "Below each other"
		}
		out.add("v", label)
	}
	return out
}

func (c *changes) actions(width int) []look.Action {
	var out keyList
	switch {
	case c.writing != nil:
		label := "Commit"
		if c.writing.amend {
			label = "Amend"
		}
		out.add("ctrl+s", label)
		out.add("esc", "Back")
		out.add(keyDrop, "Discard message")
		return out
	case c.err != "" || !c.loaded:
		return nil
	case len(c.entries) == 0:
		out.add("C", "Amend")
		return out
	}
	wide := width >= wideFrom
	diffWidth := width
	if wide {
		diffWidth = width - listWidth(width) - 1
	}
	if c.inDiff && wide || !wide && c.opened {
		return c.diffKeys(diffWidth)
	}
	return c.listActions(wide, diffWidth)
}

// diffKeys are the entries while the diff has the keyboard.
func (c *changes) diffKeys(width int) keyList {
	out := keyList{{Key: "esc", Label: "Back"}}
	out = append(out, c.diffActions(width)...)
	if c.canPick() {
		verb := c.verb()
		out.add("space", "Mark")
		if len(c.diff.Marks()) > 0 {
			out.add("s", verb+" lines")
		} else {
			out.add("s", verb+" line")
		}
		out.add("S", verb+" hunk")
	}
	if e, ok := c.current(); ok && canDiscard(e) {
		out.add("d", "Discard")
	}
	out.add(keyMenu, "Actions")
	return out
}

func (c *changes) verb() string {
	if c.sel.staged {
		return "Unstage"
	}
	return "Stage"
}

func (c *changes) listActions(wide bool, diffWidth int) keyList {
	var out keyList
	if e, ok := c.current(); ok {
		verb := "Stage"
		if e.staged {
			verb = "Unstage"
		}
		out.add("space", verb)
		if canDiscard(e) {
			out.add("d", "Discard")
		}
	}
	out.add("c", "Commit")
	if !wide {
		out.add("enter", "Diff")
	} else if c.canPick() {
		if len(c.diff.Marks()) > 0 {
			out.add("s", c.verb()+" lines")
		} else {
			out.add("S", c.verb()+" hunk")
		}
	}
	if wide {
		out = append(out, c.diffActions(diffWidth)...)
	}
	out.add(keyMenu, "Actions")
	return out
}

func (h *history) actions(width int) []look.Action {
	if h.commit != nil {
		return h.commit.actions(width)
	}
	var out keyList
	l := h.log
	if l.sel < len(l.all) {
		out.add("enter", "Show commit")
	}
	switch {
	case l.path != "":
		out.add("esc", "All files")
		if l.from != "" {
			out.add(keyCurrent, "Current branch")
		}
	case l.from != "":
		out.add("esc", "Current branch")
	}
	if l.sel < len(l.all) || l.path != "" || l.from != "" {
		out.add(keyMenu, "Actions")
	}
	return out
}

func (c *commit) actions(width int) keyList {
	out := keyList{{Key: "esc", Label: "Back"}}
	wide := width >= wideFrom
	diffWidth := width
	if wide {
		diffWidth = width - listWidth(width) - 1
	}
	if c.sel < len(c.files) && !c.inDiff {
		out.add("enter", "Diff")
	}
	if wide && len(c.files) > 0 || !wide && c.opened {
		out = append(out, c.diffActions(diffWidth)...)
	}
	out.add(keyMenu, "Actions")
	return out
}

func (b *branches) actions(int) []look.Action {
	if b.err != "" || !b.loaded || len(b.all.Branches) == 0 {
		return nil
	}
	out := keyList{{Key: "enter", Label: "Show history"}}
	if b.sel < len(b.all.Branches) && !b.all.Branches[b.sel].Current {
		out.add("s", "Switch")
	}
	out.add("n", "New branch")
	out.add("f", "Fetch")
	if n, ok := b.checkedOut(); ok {
		pull, push := "Pull", "Push"
		if n.Behind > 0 {
			pull += " ↓" + strconv.Itoa(n.Behind)
		}
		if n.Ahead > 0 {
			push += " ↑" + strconv.Itoa(n.Ahead)
		}
		out.add("p", pull)
		out.add("P", push)
	}
	out.add(keyMenu, "Actions")
	return out
}

func (s *stashes) actions(int) []look.Action {
	if s.err != "" || !s.loaded {
		return nil
	}
	out := keyList{{Key: "z", Label: "Stash changes"}, {Key: "Z", Label: "With new files"}}
	if len(s.all.Stashes) > 0 {
		out.add("a", "Apply")
		out.add("p", "Pop")
		out.add("d", "Drop")
		out.add(keyMenu, "Actions")
	}
	return out
}

// repoTitle is the line that says which repository and view is shown. The name opens the choice of repositories.
func (a *Area) repoTitle(g *page, p *place) {
	if len(p.views) == 0 {
		return
	}
	name := a.styles.Truncate(tui.Escape(look.RepoName(p.root, p.repo)), g.width)
	line := a.styles.Render(tui.StyleTitle, name)
	if len(p.repos) > 1 {
		g.targets = append(g.targets, look.TitleTarget(keyRepo,
			tui.Rect{X: 0, Y: len(g.lines), Width: width(name), Height: 1}))
	}
	if rest := g.width - width(name) - 2; rest > 0 {
		line += "  " + a.styles.Render(tui.StyleHint, a.styles.Truncate(p.views[p.view].name(), rest))
	}
	g.lines = append(g.lines, line)
}
