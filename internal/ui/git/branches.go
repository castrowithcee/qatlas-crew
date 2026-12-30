package git

import (
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

const (
	buttonLog   = "log"
	actionLog   = "log"
	actionName  = "name"
	localRef    = "refs/heads/"
	remoteRef   = "refs/remotes/"
	branchWidth = 28 // of the names where all of a branch is on one line
)

// branches is the view of all branches.
type branches struct {
	a    *Area
	at   *place
	repo string

	all    api.GitBranches // the local ones first
	loaded bool
	asking bool
	err    string
	sel    int
	list   scroll

	wide bool
	top  int // the first line of the view
}

func (a *Area) newBranches(p *place, repo string) view { return &branches{a: a, at: p, repo: repo} }

func (b *branches) name() string { return "Branches" }

func (b *branches) refresh() {
	if b.asking {
		return
	}
	b.asking = true
	req := api.GitBranchesRead{GitAt: api.GitAt{Space: b.at.tab, Repo: b.repo}, Revision: b.all.Revision}
	ask(b.a, api.MethodGitBranches, req, func(res api.GitBranches, err error) {
		b.asking = false
		switch {
		case !b.a.live(b.at, b):
		case err != nil:
			b.err, b.all, b.loaded = reason(err), api.GitBranches{}, false
		case !res.Unchanged:
			b.took(res)
		}
	})
}

// took shows the branches anew. The selection stays on its branch and on the
// same line of the screen, or near where it was.
func (b *branches) took(res api.GitBranches) {
	offset := b.sel - b.list.top
	var was api.GitBranch
	if b.sel < len(b.all.Branches) {
		was = b.all.Branches[b.sel]
	}
	slices.SortStableFunc(res.Branches, func(x, y api.GitBranch) int {
		switch {
		case x.Remote == y.Remote:
			return 0
		case x.Remote:
			return 1
		}
		return -1
	})
	b.all, b.loaded, b.err = res, true, ""
	i := slices.IndexFunc(res.Branches, func(n api.GitBranch) bool { return n.Name == was.Name && n.Remote == was.Remote })
	if i >= 0 {
		b.sel = i
	}
	b.sel = max(min(b.sel, len(res.Branches)-1), 0)
	b.list.total = len(res.Branches)
	b.list.top = b.sel - offset
	b.list.clamp()
}

func (b *branches) draw(g *page, focused bool) {
	b.wide, b.top = g.width >= wideFrom, len(g.lines)
	switch {
	case b.err != "":
		g.text(b.a.styles, tui.StyleHint, "Could not read the branches.")
		g.text(b.a.styles, tui.StyleHint, b.err)
		return
	case !b.loaded:
		g.text(b.a.styles, tui.StyleHint, "Loading…")
		return
	case len(b.all.Branches) == 0:
		g.text(b.a.styles, tui.StyleHint, "No branches.")
		return
	}
	if n, ok := b.checkedOut(); ok {
		g.text(b.a.styles, tui.StyleHint, against(n))
	}
	if b.all.Truncated {
		g.text(b.a.styles, tui.StyleWarn, "Only "+strconv.Itoa(len(b.all.Branches))+" of "+
			strconv.Itoa(b.all.Total)+" branches.")
	}
	height := 1
	if !b.wide {
		height = 2
	}
	b.list.lay(g, len(b.all.Branches), height)
	g.entries(b.a.styles, &b.list, func() {
		for i := b.list.top; i < len(b.all.Branches) && g.room() > 0; i++ {
			b.drawBranch(g, b.all.Branches[i], i == b.sel, focused)
		}
	}, func() {})
}

// drawBranch draws one: "*" marks the checked out one, "remote" one of a remote.
func (b *branches) drawBranch(g *page, n api.GitBranch, selected, focused bool) {
	mark := "  "
	if n.Current {
		mark = "* "
	}
	name := tui.Escape(n.Name)
	if n.Remote {
		name = "remote " + name
	}
	state := ""
	if n.Ahead > 0 {
		state += " ↑" + strconv.Itoa(n.Ahead)
	}
	if n.Behind > 0 {
		state += " ↓" + strconv.Itoa(n.Behind)
	}
	if n.Gone {
		state += " gone"
	}
	age, subject := b.a.age(n.When), tui.Escape(n.Subject)
	if b.wide {
		name = tui.Pad(b.a.styles.Truncate(name, branchWidth), branchWidth)
		b.a.row(g, mark+name+" "+tui.Pad(state, 12)+" "+tui.Pad(age, 4)+" "+subject, selected, focused)
		return
	}
	b.a.row(g, mark+name+state, selected, focused)
	if g.room() > 0 {
		g.lines = append(g.lines, "    "+b.a.styles.Truncate(age+" "+subject, max(g.width-4, 0)))
	}
}

// branchKeys are the keys that change something.
var branchKeys = map[string]string{"s": actionSwitch, "n": actionNew, "f": actionFetch, "p": actionPull, "P": actionPush}

func (b *branches) key(msg tea.KeyPressMsg) (done bool) {
	s := msg.String()
	by, moves := step(s, b.list.rows, len(b.all.Branches))
	if (moves || s == "enter" || s == "m") && b.list.bring(b.sel) {
		return false
	}
	if moves {
		b.sel = max(min(b.sel+by, len(b.all.Branches)-1), 0)
		b.list.reveal(b.sel)
		return false
	}
	switch s {
	case "esc":
		b.a.turn(0)
	case "enter":
		b.press(buttonLog)
	case "m":
		b.a.menu(b, 1, b.top+1)
	default:
		if id := branchKeys[s]; id == actionSwitch || id == actionNew {
			b.press(id)
		} else {
			b.do(id)
		}
	}
	return false
}

func (b *branches) take(msg tea.Msg) {
	if m, ok := msg.(newBranchMsg); ok && m.view == b {
		b.create(m.name)
	}
	if m, ok := msg.(action); ok && m.view == b {
		if m.do == actionName {
			b.a.host.CopyPath(m.path)
		} else {
			b.press(m.do)
		}
	}
}

func (b *branches) press(id string) {
	switch id {
	case actionSwitch, actionNew, buttonLog, buttonActions, buttonCompare: // they are about the selected branch
		if b.list.bring(b.sel) {
			return
		}
	}
	switch {
	case id == buttonCompare:
		b.compare()
	case b.do(id):
	case id == buttonBack:
		b.a.turn(0)
	case id == buttonActions:
		b.a.menu(b, 1, b.top+1)
	case id == buttonLog && b.sel < len(b.all.Branches):
		b.a.showHistory(b.history(b.all.Branches[b.sel]))
	}
}

// history names the history of a branch, the checked out one as the one of the
// view.
func (b *branches) history(n api.GitBranch) historyMsg {
	switch {
	case n.Current:
		return historyMsg{place: b.at}
	case n.Remote:
		return historyMsg{place: b.at, from: remoteRef + n.Name, label: n.Name}
	}
	return historyMsg{place: b.at, from: localRef + n.Name, label: n.Name}
}

func (b *branches) longPressAt(_, y int) bool {
	_, ok := b.list.at(y)
	return ok
}

func (b *branches) gesture(g ui.Gesture) {
	i, on := b.list.at(g.LY)
	switch {
	case g.Kind == ui.WheelStep && !g.Sideways:
		b.list.wheel(g.Steps)
	case g.Kind == ui.LongPress || g.Kind == ui.Click && g.Button == ui.Right:
		if on {
			b.sel = i
			b.a.menu(b, g.LX, g.LY)
		}
	case g.Button == ui.Left && (g.Kind == ui.Click || g.Kind == ui.DoubleClick):
		if on {
			b.sel = i
			if g.Kind == ui.DoubleClick {
				b.press(buttonLog)
			}
		}
	}
}

// choices are what can be done with the selected branch.
func (b *branches) choices() []ui.Choice {
	if b.sel >= len(b.all.Branches) {
		return nil
	}
	choice := func(label, do string) ui.Choice { return ui.Choice{Label: label, Msg: action{b, do, ""}} }
	n := b.all.Branches[b.sel]
	var choices []ui.Choice
	if !n.Current {
		choices = append(choices, choice("Switch to this branch", actionSwitch))
	}
	choices = append(choices, choice("History of this branch", actionLog))
	choices = append(choices, b.compareChoices()...)
	choices = append(choices, ui.Choice{}, choice("New branch...", actionNew), choice("Fetch", actionFetch))
	if _, ok := b.checkedOut(); ok {
		choices = append(choices, choice("Pull", actionPull), choice("Push", actionPush))
	}
	return append(choices, ui.Choice{}, ui.Choice{Label: "Copy name", Msg: action{b, actionName, n.Name}})
}

func (b *branches) typing() bool { return false }

func (b *branches) more() []ui.Choice { return b.choices() }
