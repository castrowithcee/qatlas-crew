package git

import (
	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// action is something a menu or a button of the view does.
type action struct {
	view view
	do   string
	path string
}

const (
	actionShow  = "show"
	actionCopy  = "copy"
	actionBlame = "blame"
)

func (c *changes) take(msg tea.Msg) {
	switch m := msg.(type) {
	case discardMsg:
		c.takeDiscard(m)
	case rewriteMsg:
		if m.view == c {
			c.submit(m.m, true)
		}
	case dropMsg:
		if m.view == c {
			c.dropped(m.m)
		}
	}
	if m, ok := msg.(action); ok && m.view == c {
		switch m.do {
		case buttonBranches, buttonHistory, buttonStashes:
			c.a.press(m.do, 0, 0)
		case actionCopy:
			c.a.host.CopyPath(m.path)
		case actionShow:
			c.open()
		case actionBlame:
			c.a.blame(c.repo, m.path)
		default:
			c.press(m.do)
		}
	}
}

// open turns to the diff of the selected entry.
func (c *changes) open() {
	switch {
	case !c.has:
	case c.a.apart:
		c.a.hand(c.a.choice(c.repo, c.sel, api.GitCommit{}), true)
	default:
		c.inDiff, c.opened = true, true
	}
}

// back goes from the diff to the list, where there is one.
func (c *changes) back() { c.inDiff, c.opened = c.a.alone, c.a.alone }

func (c *changes) key(msg tea.KeyPressMsg) (done bool) {
	switch {
	case c.writing != nil:
		c.messageKey(c.writing, msg)
		return false
	case c.editing:
		c.findKey(msg)
		return false
	}
	switch s := msg.String(); {
	case s == "esc" && c.a.alone && len(c.diff.Marks()) == 0:
		return true
	case s == "ctrl+f":
		c.startFind()
	case !c.a.apart && c.hunkKey(s):
	case s == "m":
		if !c.bring() {
			c.a.menu(c, 1, c.layout.top+1)
		}
	case c.inDiff && c.layout.wide || !c.layout.wide && c.opened:
		c.openKey(s)
	default:
		return c.listKey(s)
	}
	return false
}

// openKey takes the keys while the diff has them.
func (c *changes) openKey(s string) {
	switch s {
	case "esc", "backspace":
		if len(c.diff.Marks()) > 0 {
			c.diff.ClearMarks()
		} else {
			c.back()
		}
	case "up", "k":
		c.diff.MoveCursor(-1)
	case "down", "j":
		c.diff.MoveCursor(1)
	case "space":
		c.diff.MarkCursor()
	case "s":
		c.do(actionLines)
	case "S":
		c.do(actionHunk)
	case "d", "delete":
		c.do(actionDiscard)
	default:
		c.diffKey(s)
	}
}

// listKeys are the keys of the list that change something.
var listKeys = map[string]string{
	"s": actionLines, "S": actionHunk, "space": actionStage, "a": actionStageAll, "u": actionNoneAll, "d": actionDiscard,
	"delete": actionDiscard, "c": actionWrite, "C": actionAmend,
}

func (c *changes) listKey(s string) (done bool) {
	by, moves := step(s, c.layout.listRows, len(c.entries))
	if (moves || s == "enter") && c.bring() {
		return false
	}
	if moves {
		c.move(by)
		return false
	}
	if id, ok := listKeys[s]; ok {
		if id != actionLines && id != actionHunk || c.layout.wide {
			c.do(id) // lines and hunks only where the diff shows beside the list
		}
		return false
	}
	switch s {
	case "esc":
		if !c.finding {
			return true
		}
		c.stopFind()
	case "enter":
		c.open()
	}
	return false
}

// entryAt is the entry at x, y of the area.
func (c *changes) entryAt(x, y int) (index int, ok bool) {
	l := c.layout
	row := c.top + y - l.listTop
	if x >= l.listWidth || y < l.listTop || y >= l.listTop+l.listRows || row >= len(c.rows) {
		return 0, false
	}
	return c.rows[row].entry, c.rows[row].entry >= 0
}

func (c *changes) longPressAt(x, y int) bool {
	if c.writing != nil {
		return false
	}
	_, ok := c.entryAt(x, y)
	return ok || c.onDiff(x, y)
}

func (c *changes) gesture(g ui.Gesture) {
	left := g.Button == ui.Left
	if g.Kind == ui.Click {
		c.editing = false
	}
	switch {
	case g.Kind == ui.WheelStep:
		c.wheel(g)
	case c.inFind(g):
	case g.Kind == ui.LongPress || g.Kind == ui.Click && g.Button == ui.Right:
		c.contextMenu(g.LX, g.LY)
	case left && c.selects(g, c.canPick()):
	case left && drags(g):
		c.markDrag(g)
	case left && (g.Kind == ui.Click || g.Kind == ui.DoubleClick):
		c.click(g.LX, g.LY)
	}
}

func (c *changes) wheel(g ui.Gesture) {
	l := c.layout
	overList := g.LX < l.listWidth
	switch {
	case g.Sideways && !overList:
		c.diff.Sideways(g.Steps)
	case g.Sideways:
	case overList:
		c.top = max(min(c.top+g.Steps*tui.WheelTextLines, len(c.rows)-l.listRows), 0)
	default:
		c.diff.Scroll(g.Steps * tui.WheelTextLines)
	}
}

func (c *changes) click(x, y int) {
	if i, ok := c.entryAt(x, y); ok {
		c.choose(i)
		c.inDiff = false
		if !c.layout.wide {
			c.open()
		}
		return
	}
	c.pickDiff(x, y)
}

// pickDiff marks the line clicked, or all of the hunk on its head.
func (c *changes) pickDiff(x, y int) {
	if !c.onDiff(x, y) || c.diff.OnBar(x-c.diffX) || !c.canPick() {
		c.clickDiff(x, y)
		return
	}
	c.inDiff = true
	c.diff.ToggleAt(x-c.diffX, y-c.diffTop)
}

// markDrag marks the lines a drag goes over, unless it holds the scrollbar.
func (c *changes) markDrag(g ui.Gesture) {
	x, y := g.StartX-g.X+g.LX, g.StartY-g.Y+g.LY
	if !c.onDiff(x, y) || c.diff.OnBar(x-c.diffX) || !c.canPick() {
		c.drag(g)
		return
	}
	if g.Kind == ui.DragStart {
		c.marked = c.diff.Marks()
		c.inDiff = true
	}
	c.diff.MarkRange(c.marked, y-c.diffTop, g.LY-c.diffTop)
}

func (c *changes) press(id string) {
	switch id {
	case buttonBack:
		c.back()
	case buttonNext, buttonSplit:
		c.pressDiff(id)
	case buttonFind:
		c.startFind()
	case buttonDrop:
		c.drop(c.writing)
	case buttonCancel:
		c.writing = nil
	case buttonSubmit:
		c.submit(c.writing, false)
	case actionPush, actionPull:
		c.sync(id)
	default:
		c.do(id)
	}
}

// sync pulls or pushes the checked out branch.
func (c *changes) sync(id string) {
	title, method := "Pull", api.MethodGitPull
	if id == actionPush {
		title, method = "Push", api.MethodGitPush
	}
	c.a.sync(c.at, title, method, api.GitSync{GitAt: c.gitAt(), Branch: c.status.Branch})
}

// contextMenu selects the entry under the pointer and opens the menu for it.
func (c *changes) contextMenu(x, y int) {
	if i, ok := c.entryAt(x, y); ok {
		c.choose(i)
		c.inDiff = false
		c.a.menu(c, x, y)
		return
	}
	if c.onDiff(x, y) {
		c.inDiff = true
		c.diff.Point(y - c.diffTop)
		c.a.menu(c, x, y)
	}
}

// changeChoices are the entries of a menu that change something.
func (c *changes) changeChoices(choice func(label, do string) ui.Choice) (out []ui.Choice) {
	e, ok := c.current()
	if !ok {
		return nil
	}
	verb := "Stage"
	if e.staged {
		verb = "Unstage"
	}
	if (c.inDiff || c.layout.wide) && c.canPick() {
		lines := verb + " line"
		if len(c.diff.Marks()) > 0 {
			lines = verb + " marked lines"
		}
		out = append(out, choice(lines, actionLines), choice(verb+" hunk", actionHunk))
	}
	out = append(out, choice(verb+" file", actionStage))
	if c.a.alone {
		return out
	}
	return append(out, choice("Stage all", actionStageAll), choice("Unstage all", actionNoneAll),
		choice("Commit...", actionWrite), choice("Amend last commit...", actionAmend))
}

// choices are what can be done with the selected entry.
func (c *changes) choices() []ui.Choice {
	if _, ok := c.current(); !ok {
		return nil
	}
	return c.withDiscard(c.entryChoices())
}

// withDiscard adds what throws changes away, on its own at the end.
func (c *changes) withDiscard(choices []ui.Choice) []ui.Choice {
	if e, ok := c.current(); ok && canDiscard(e) {
		choices = append(choices, ui.Choice{}, ui.Choice{Label: "Discard changes...", Msg: action{c, actionDiscard, c.sel.path}})
	}
	return choices
}

// more are all of that menu and what the actions above have no room for.
func (c *changes) more() (choices []ui.Choice) {
	if c.err != "" || !c.loaded || c.writing != nil {
		return nil
	}
	if c.a.alone {
		return c.choices()
	}
	choice := func(label, do string) { choices = append(choices, ui.Choice{Label: label, Msg: action{c, do, ""}}) }
	if c.has {
		choices = c.entryChoices()
	} else {
		choice("Amend last commit...", actionAmend)
	}
	choices = append(choices, ui.Choice{})
	if c.status.Upstream != "" {
		choice("Pull", actionPull)
	}
	if !c.layout.wide && !look.Narrow && c.status.Ahead > 0 {
		choice("Push", actionPush)
	}
	choice("Find", buttonFind)
	if !c.layout.wide {
		choice("Branches", buttonBranches)
		choice("History", buttonHistory)
		choice("Stashes", buttonStashes)
	}
	return c.withDiscard(choices)
}

func (c *changes) entryChoices() []ui.Choice {
	choice := func(label, do string) ui.Choice {
		return ui.Choice{Label: label, Msg: action{c, do, c.sel.path}}
	}
	var choices []ui.Choice
	if !c.inDiff {
		choices = append(choices, choice("Show diff", actionShow))
	}
	choices = append(choices, c.diffChoices(choice)...)
	choices = append(choices, ui.Choice{})
	choices = append(choices, c.changeChoices(choice)...)
	choices = append(choices, ui.Choice{})
	if e := c.entries[c.selected()]; e.group != groupUntracked && !c.a.alone {
		choices = append(choices, ui.Choice{Label: "History of this file", Msg: historyMsg{place: c.at, path: c.sel.path}})
	}
	if e := c.entries[c.selected()]; e.group != groupUntracked {
		choices = append(choices, c.a.blameChoices(c, e.change)...)
	}
	choices = append(choices, choice("Copy path", actionCopy))
	if !c.layout.wide && c.opened && !c.a.alone {
		choices = append(choices, ui.Choice{Label: "Back", Msg: action{c, buttonBack, c.sel.path}, As: "Back to the list"})
	}
	return choices
}
