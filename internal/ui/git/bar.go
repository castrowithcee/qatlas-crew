package git

import (
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// What the actions above, the buttons below and the menus of the views do.
const (
	buttonBack    = "back"
	buttonNext    = "next"
	buttonSplit   = "split"
	buttonActions = "actions" // opens the rest of the actions
	buttonFind    = "find"
	buttonDrop    = "drop-message"
	buttonCancel  = "cancel"
	buttonSubmit  = "submit"
	// The views, in the order of their number keys.
	buttonChanges  = "1"
	buttonHistory  = "2"
	buttonBranches = "3"
	buttonStashes  = "4"
	// The keys of the choice of repositories and of dropping a message.
	keyRepo = "r"
	keyDrop = "ctrl+d"
)

// keyList collects the actions above a view.
type keyList []look.Action

// add appends an action: what a click does and the key that does the same.
func (l *keyList) add(id, key, label string) {
	*l = append(*l, look.Action{ID: id, Key: key, Label: label})
}

// barActions are the actions above what is on the screen: only what applies there.
func (a *Area) barActions(width int) []look.Action {
	v := a.current()
	if v == nil || a.at.job != nil {
		return nil
	}
	out := v.actions(width)
	if width < wideFrom && !look.Narrow {
		out = fitted(look.Iconed(a.iconStyles(), out), width)
	}
	return out
}

// roomy reports that actions show as signs beyond the few of the narrow view, for that they have no room as names.
func roomy(width int) bool { return width >= wideFrom || !look.Narrow }

// fitted leaves to "More", which is the last one, what one line of signs does not hold.
func fitted(actions []look.Action, width int) []look.Action {
	for n := len(actions); n > 1 && actions[n-1].ID == buttonActions && look.LeastWidth(actions) > width; n-- {
		actions = slices.Delete(actions, n-2, n-1)
	}
	return actions
}

// bottom are the buttons that confirm or dismiss what covers the views.
func (a *Area) bottom() []look.Button {
	if j := a.at.job; j != nil {
		switch {
		case !j.running:
			return []look.Button{{ID: "esc", Label: "Close"}}
		case j.id != "":
			return []look.Button{{ID: "c", Label: "Cancel"}}
		}
		return nil
	}
	if c, ok := a.current().(*changes); ok && c.writing != nil {
		label := "Commit"
		if c.writing.amend {
			label = "Amend"
		}
		return []look.Button{{ID: buttonCancel, Label: "Cancel"}, {ID: buttonSubmit, Label: label, Accent: true}}
	}
	return nil
}

// listWidth is the width of the list beside the diff.
func listWidth(width int) int { return min(max(width*2/5, minList), maxList) }

// splitAction turns the diff in width cells, where it can be turned.
func (p *pane) splitAction(out *keyList, width int) {
	p.diff.Arrange(width)
	if p.diff.Empty() || !p.diff.CanSplit() {
		return
	}
	label := "Side by side"
	if p.diff.Split() {
		label = "Below each other"
	}
	out.add(buttonSplit, "v", label)
}

func (c *changes) verb() string {
	if c.sel.staged {
		return "Unstage"
	}
	return "Stage"
}

// syncLabel is the name of a pull or push with the number of commits it moves.
func syncLabel(name, arrow string, n int) string {
	if n > 0 {
		name += " " + arrow + strconv.Itoa(n)
	}
	return name
}

func (c *changes) actions(width int) []look.Action {
	var out keyList
	if c.writing != nil {
		out.add(buttonDrop, keyDrop, "Discard message")
		return out
	}
	if c.err != "" || !c.loaded {
		return nil
	}
	if c.a.alone {
		c.oneActions(&out, width)
		return out
	}
	all := roomy(width)
	c.entryActions(&out, all)
	if c.status.Ahead > 0 {
		out.add(actionPush, "", syncLabel("Push", "↑", c.status.Ahead))
	}
	if all {
		if c.status.Behind > 0 {
			out.add(actionPull, "", syncLabel("Pull", "↓", c.status.Behind))
		}
		if c.a.besideList(width) && c.has {
			c.splitAction(&out, width-listWidth(width)-1)
		}
		out.add(buttonFind, "ctrl+f", "Find")
		out.add(buttonBranches, buttonBranches, "Branches")
		out.add(buttonHistory, buttonHistory, "History")
		out.add(buttonStashes, buttonStashes, "Stashes")
	}
	out.add(buttonActions, "", "More")
	return out
}

// oneActions are those in the tab for diffs.
func (c *changes) oneActions(out *keyList, width int) {
	if _, ok := c.current(); ok {
		out.add(actionStage, "", c.verb())
		if c.canPick() && len(c.diff.Marks()) > 0 {
			out.add(actionLines, "s", c.verb()+" lines")
		}
	}
	c.splitAction(out, width)
}

// entryActions are those about the selected entry and what is staged.
func (c *changes) entryActions(out *keyList, wide bool) {
	e, ok := c.current()
	if !ok {
		return
	}
	verb := "Stage"
	if e.staged {
		verb = "Unstage"
	}
	out.add(actionStage, "space", verb)
	if c.canPick() && len(c.diff.Marks()) > 0 {
		out.add(actionLines, "s", c.verb()+" lines")
	}
	if wide && canDiscard(e) {
		out.add(actionDiscard, "delete", "Discard")
	}
	out.add(actionWrite, "c", "Commit")
}

func (h *history) actions(width int) []look.Action {
	if h.commit != nil {
		return h.commit.actions(width)
	}
	var out keyList
	l := h.log
	switch {
	case h.picking:
		out.add(buttonPickCancel, "esc", "Cancel compare")
	case h.a.comparable() && len(l.all) > 1:
		out.add(buttonCompare, "", "Compare")
	}
	if l.path != "" {
		out.add(buttonAllFiles, "esc", "All files")
	}
	if l.from != "" {
		key := "esc"
		if l.path != "" {
			key = "b"
		}
		out.add(buttonCurrent, key, "Current branch")
	}
	return out
}

func (c *commit) actions(width int) []look.Action {
	var out keyList
	wide := width >= wideFrom
	diffWidth := width
	if wide {
		diffWidth = width - listWidth(width) - 1
	}
	if wide && len(c.files) > 0 || !wide && (c.opened || c.h.a.alone) {
		c.splitAction(&out, diffWidth)
		if !c.diff.Empty() {
			out.add(buttonNext, "n", "Next change")
		}
	}
	out.add(actionCopyHash, "", "Copy hash")
	return out
}

func (b *branches) actions(width int) []look.Action {
	if b.err != "" || !b.loaded || len(b.all.Branches) == 0 {
		return nil
	}
	var out keyList
	wide, all := width >= wideFrom, roomy(width)
	if all {
		out.add(buttonLog, "enter", "Show history")
	}
	if b.sel < len(b.all.Branches) && !b.all.Branches[b.sel].Current {
		out.add(actionSwitch, "s", "Switch")
	}
	if all {
		if b.canCompare() {
			out.add(buttonCompare, "", "Compare")
		}
		out.add(actionNew, "n", "New branch")
		out.add(actionFetch, "f", "Fetch")
	}
	if n, ok := b.checkedOut(); ok {
		out.add(actionPull, "p", syncLabel("Pull", "↓", n.Behind))
		out.add(actionPush, "P", syncLabel("Push", "↑", n.Ahead))
	}
	if !wide {
		out.add(buttonActions, "", "More")
	}
	return out
}

func (s *stashes) actions(width int) []look.Action {
	if s.err != "" || !s.loaded {
		return nil
	}
	var out keyList
	wide, all := width >= wideFrom, roomy(width)
	out.add(actionStash, "z", "Stash changes")
	if all {
		out.add(actionStashNew, "Z", "With new files")
	}
	if len(s.all.Stashes) > 0 {
		out.add(actionApply, "a", "Apply")
		out.add(actionPop, "p", "Pop")
		if all {
			out.add(actionDrop, "delete", "Drop")
		}
	}
	if !wide {
		out.add(buttonActions, "", "More")
	}
	return out
}
