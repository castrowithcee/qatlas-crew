package git

import (
	"strconv"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	buttonCompare = "compare"
	buttonSwap    = "swap"
	buttonFull    = "full"
	// buttonPickCancel ends the choice of commits in the history.
	buttonPickCancel = "cancel-compare"
)

// side is one state of a comparison: what the server is asked for and what it is called. Once the server has resolved
// it, rev is the commit, so that the view stays with it.
type side struct{ rev, label string }

// rangeSpec is what a comparison is about. Between branches, what the new one changed since both split counts first,
// unless full is set.
type rangeSpec struct {
	old, new       side
	branches, full bool
}

func (s rangeSpec) title() string { return tui.Escape(s.old.label) + "→" + tui.Escape(s.new.label) }

// comparable reports that the server compares states.
func (a *Area) comparable() bool { return a.client.Can(proto.CapGitCompare) }

// compare is the view of two states: the files that differ and the diff of the selected one.
type compare struct {
	a    *Area
	at   *place
	repo string
	spec rangeSpec

	res    api.GitCompare
	loaded bool
	asking bool
	gen    int // counts the questions, so an older answer is dropped
	err    string
	id     key // of what was handed to the tab for diffs
	sel    int
	list   scroll

	pane

	opened bool // where only one of both fits, the diff is on the screen
	wide   bool
	width  int // of the list, 0 while it is not there
	top    int // the first line of the view
}

func (a *Area) newCompare(p *place, repo string, spec rangeSpec) *compare {
	c := &compare{a: a, at: p, repo: repo, spec: spec}
	c.pane = a.newPane(func() bool { return a.live(c.at, c) },
		func() (key, bool) {
			if !c.loaded || c.sel >= len(c.res.Files) {
				return key{}, false
			}
			return key{path: c.res.Files[c.sel].Path, span: c.res.From + ".." + c.res.New}, true
		},
		func(k key, offset int) (string, any) {
			return api.MethodGitCompareDiff, api.GitCompareDiffRead{
				GitAt: c.gitAt(), From: c.res.From, New: c.res.New, Path: k.path, Offset: offset,
			}
		})
	return c
}

// rangeChoice is a comparison for the tab for diffs.
func (a *Area) rangeChoice(repo string, spec rangeSpec) chosen {
	k := key{span: spec.old.rev + ".." + spec.new.rev + " " + strconv.FormatBool(spec.full)}
	one := a.choice(repo, k, api.GitCommit{})
	one.spec = spec
	return one
}

// comparisons counts those that were opened, so that one opened again is read again: its branches may have moved.
var comparisons atomic.Int64

// showCompare opens a comparison, in the tab for diffs or in place of the view.
func (a *Area) showCompare(repo string, spec rangeSpec) {
	if a.apart {
		one := a.rangeChoice(repo, spec)
		one.span += " " + strconv.FormatInt(comparisons.Add(1), 10)
		a.hand(one, true)
		return
	}
	a.at.compared = a.newCompare(a.at, repo, spec)
	a.at.compared.refresh()
}

// showOne shows what was handed to the tab for diffs. The same comparison stays as it is.
func (a *Area) showOne(one chosen) {
	if c, ok := a.current().(*compare); ok && c.repo == one.repo && c.id == one.key {
		return
	}
	c := a.newCompare(a.at, one.repo, one.spec)
	c.id = one.key
	a.at.views = []view{c}
	a.at.view = 0
}

func (c *compare) name() string { return "Compare" }

func (c *compare) gitAt() api.GitAt { return api.GitAt{Space: c.at.tab, Repo: c.repo} }

// refresh reads the comparison, whose commits never change, until it is there.
func (c *compare) refresh() {
	if c.loaded {
		c.catchUp()
		return
	}
	if c.asking {
		return
	}
	c.asking = true
	gen := c.gen
	req := api.GitCompareRead{
		GitAt: c.gitAt(), Old: c.spec.old.rev, New: c.spec.new.rev, SinceBase: c.spec.branches && !c.spec.full,
	}
	ask(c.a, api.MethodGitCompare, req, func(res api.GitCompare, err error) {
		if gen != c.gen || !c.a.live(c.at, c) {
			if gen == c.gen {
				c.asking = false
			}
			return
		}
		c.asking = false
		if err != nil {
			c.err = reason(err)
			return
		}
		c.took(res)
	})
}

func (c *compare) took(res api.GitCompare) {
	was := ""
	if c.sel < len(c.res.Files) {
		was = c.res.Files[c.sel].Path
	}
	c.res, c.loaded, c.err, c.sel = res, true, "", 0
	for i, f := range res.Files {
		if f.Path == was {
			c.sel = i
		}
	}
	c.spec.old.rev, c.spec.new.rev = res.Old, res.New
	c.clearDiff()
	c.loadDiff()
}

// anew asks again for what spec now says. The selected file stays if it is still there.
func (c *compare) anew() {
	c.gen++
	c.loaded, c.asking, c.err = false, false, ""
	c.clearDiff()
	c.refresh()
}

func (c *compare) way(width int) string {
	switch {
	case c.opened && width < wideFrom && !c.a.alone:
		return "Files"
	case c.a.alone:
		return ""
	}
	return c.at.views[c.at.view].name()
}

func (c *compare) actions(width int) []look.Action {
	var out keyList
	if !c.loaded {
		return nil
	}
	out.add(buttonSwap, "", "Swap sides")
	if c.spec.branches && c.res.Missing == "" {
		label := "Full difference"
		if c.spec.full {
			label = "Since common base"
		}
		out.add(buttonFull, "", label)
	}
	diffWidth := width
	if width >= wideFrom {
		diffWidth = width - listWidth(width) - 1
	}
	if width >= wideFrom || c.opened || c.a.alone {
		c.splitAction(&out, diffWidth)
		if !c.diff.Empty() {
			out.add(buttonNext, "n", "Next change")
		}
	}
	return out
}

func (c *compare) press(id string) {
	switch id {
	case buttonBack:
		if c.wide && !c.a.alone {
			c.inDiff, c.opened = false, false // beside the files there is one way only
		}
		c.back()
	case buttonSwap:
		c.spec.old, c.spec.new = c.spec.new, c.spec.old
		if c.a.alone {
			c.a.one.spec = c.spec // for the name of the tab
		}
		c.anew()
	case buttonFull:
		c.spec.full = !c.spec.full
		c.anew()
	case buttonNext, buttonSplit:
		c.pressDiff(id)
	case buttonActions:
		c.a.menu(c, 1, c.top+1)
	}
}

// back goes from the diff to the files, and from them to where the comparison was opened.
func (c *compare) back() {
	if c.opened && !c.wide || c.inDiff {
		c.inDiff, c.opened = false, false
		return
	}
	if !c.a.alone {
		c.a.turn(c.at.view)
	}
}

func (c *compare) choose(i int) {
	if i != c.sel {
		c.sel = i
		c.clearDiff()
		c.loadDiff()
	}
}

func (c *compare) openDiff() {
	if c.sel < len(c.res.Files) {
		c.inDiff, c.opened = true, true
	}
}

func (c *compare) key(msg tea.KeyPressMsg) (done bool) {
	s := msg.String()
	by, moves := step(s, c.list.rows, len(c.res.Files))
	switch {
	case s == "esc" && c.a.alone && !c.inDiff:
		return true
	case c.hunkKey(s):
	case s == "m":
		c.a.menu(c, 1, c.top+1)
	case s == "esc" || s == "backspace":
		c.back()
	case c.inDiff:
		c.diffKey(s)
	case s == "enter":
		c.openDiff()
	case moves && len(c.res.Files) > 0:
		c.choose(max(min(c.sel+by, len(c.res.Files)-1), 0))
		c.list.reveal(c.sel)
	}
	return false
}

func (c *compare) fileAt(x, y int) (int, bool) {
	i, ok := c.list.at(y)
	if !ok || x >= c.width {
		return 0, false
	}
	return i, true
}

func (c *compare) longPressAt(x, y int) bool {
	_, ok := c.fileAt(x, y)
	return ok || c.onDiff(x, y)
}

func (c *compare) hoverAt(x, y int) (ui.Rect, bool) {
	if _, ok := c.fileAt(x, y); ok {
		return c.list.entry(y, c.width)
	}
	return c.diffBarAt(x, y)
}

func (c *compare) gesture(g ui.Gesture) {
	left := g.Button == ui.Left
	switch {
	case g.Kind == ui.WheelStep:
		c.wheel(g)
	case g.Kind == ui.LongPress || g.Kind == ui.Click && g.Button == ui.Right:
		c.contextMenu(g.LX, g.LY)
	case left && c.selects(g, false):
	case left && drags(g):
		c.drag(g)
	case left && (g.Kind == ui.Click || g.Kind == ui.DoubleClick):
		if i, ok := c.fileAt(g.LX, g.LY); ok {
			c.choose(i)
			c.inDiff = false
			if !c.wide && !c.a.alone {
				c.openDiff()
			}
			return
		}
		c.clickDiff(g.LX, g.LY)
	}
}

func (c *compare) wheel(g ui.Gesture) {
	overList := g.LX < c.width && !c.onDiff(g.LX, g.LY)
	switch {
	case g.Sideways && !overList:
		c.diff.Sideways(g.Steps)
	case g.Sideways:
	case overList:
		c.list.wheel(g.Steps)
	default:
		c.diff.Scroll(g.Steps * tui.WheelTextLines)
	}
}

func (c *compare) contextMenu(x, y int) {
	if i, ok := c.fileAt(x, y); ok {
		c.choose(i)
		c.inDiff = false
	} else if c.onDiff(x, y) {
		c.inDiff = true
	}
	c.a.menu(c, x, y)
}

func (c *compare) choices() []ui.Choice {
	choice := func(label, do string) ui.Choice { return ui.Choice{Label: label, Msg: action{c, do, ""}} }
	var out []ui.Choice
	if c.loaded && c.sel < len(c.res.Files) {
		if !c.inDiff {
			out = append(out, choice("Show diff", actionShow))
		}
		out = append(out, c.diffChoices(choice)...)
		out = append(out, ui.Choice{Label: "Copy path", Msg: action{c, actionCopy, c.res.Files[c.sel].Path}}, ui.Choice{})
	}
	for _, a := range c.actions(wideFrom) {
		if a.ID == buttonSwap || a.ID == buttonFull {
			out = append(out, choice(a.Label, a.ID))
		}
	}
	if !c.a.alone {
		out = append(out, ui.Choice{}, ui.Choice{Label: "Back", Msg: action{c, buttonBack, ""}, As: "Back to the list"})
	}
	return out
}

func (c *compare) more() []ui.Choice { return c.choices() }

func (c *compare) take(msg tea.Msg) {
	m, ok := msg.(action)
	if !ok || m.view != c {
		return
	}
	switch m.do {
	case actionCopy:
		c.a.host.CopyPath(m.path)
	case actionShow:
		c.openDiff()
	default:
		c.press(m.do)
	}
}

func (c *compare) typing() bool { return false }
