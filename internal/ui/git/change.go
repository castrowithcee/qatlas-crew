package git

import (
	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The things the view does with what is not committed.
const (
	actionStage    = "stage"
	actionUnstage  = "unstage"
	actionStageAll = "stage-all"
	actionNoneAll  = "unstage-all"
	actionDiscard  = "discard"
	actionLines    = "lines"
	actionHunk     = "hunk"
	actionWrite    = "commit"
	actionAmend    = "amend"
)

// discardMsg is the answer to the question before discarding.
type discardMsg struct {
	view           *changes
	path, revision string
}

// change sends a method that changes the repository and then reads it anew.
func (c *changes) change(method string, params any) {
	if c.busy {
		return
	}
	c.busy, c.note = true, ""
	ask(c.a, method, params, func(_ struct{}, err error) {
		c.busy = false
		c.a.tellOthers()
		if !c.a.live(c.at, c) {
			return
		}
		if err != nil {
			c.say(look.LevelCritical, "Not done: "+reason(err))
		}
		c.reread()
	})
}

// reread asks for the status, after the answer of a question that is under way if there is one.
func (c *changes) reread() {
	if c.asking {
		c.again = true
		return
	}
	c.refresh()
}

// current is the selected entry.
func (c *changes) current() (entry, bool) {
	if i := c.selected(); i >= 0 {
		return c.entries[i], true
	}
	return entry{}, false
}

// toggleFile stages the selected file, or takes it back where it is staged.
func (c *changes) toggleFile() {
	if e, ok := c.current(); ok {
		method := api.MethodGitStage
		if e.staged {
			method = api.MethodGitUnstage
		}
		c.change(method, api.GitFiles{GitAt: c.gitAt(), Path: e.path, Revision: e.change.Revision})
	}
}

func (c *changes) stageAll(staged bool) {
	method, rev := api.MethodGitStage, c.status.Revision
	if staged {
		method, rev = api.MethodGitUnstage, c.status.Staged
	}
	c.change(method, api.GitFiles{GitAt: c.gitAt(), All: true, Revision: rev})
}

// canDiscard reports that the entry is one whose working tree side can be given up.
func canDiscard(e entry) bool {
	ch := e.change
	return !ch.Unmerged && !ch.Submodule && (ch.Untracked || ch.Tree != "" && ch.Tree != "R" && ch.Tree != "C")
}

// askDiscard says what is lost and asks.
func (c *changes) askDiscard() {
	e, ok := c.current()
	if !ok || !canDiscard(e) {
		c.say(look.LevelWarning, "Nothing to discard here.")
		return
	}
	lost := "Everything changed in " + e.path + " and not staged is lost."
	if e.change.Untracked {
		lost = e.path + " is in no commit. The file is removed."
	}
	c.a.host.Ask(ui.Question{
		Title: "Discard changes?", Lines: []string{lost, "A copy stays in the state folder of the server."},
		Choices: []ui.Choice{{Label: "Discard", Msg: discardMsg{c, e.path, e.change.Revision}}, {Label: "Cancel"}},
	})
}

// moveLines stages the given lines of the diff shown, or takes them back on the staged side.
func (c *changes) moveLines(lines [][2]int) {
	if !c.canPick() || len(lines) == 0 {
		return
	}
	picks := make([]api.GitPick, len(lines))
	for i, l := range lines {
		picks[i] = api.GitPick{Hunk: l[0], Line: l[1]}
	}
	c.change(api.MethodGitLines, api.GitLines{GitAt: c.gitAt(), Path: c.sel.path, Staged: c.sel.staged, Revision: c.doc.revision, Lines: picks})
	c.diff.ClearMarks()
}

// canPick reports that the whole diff shown belongs to the selection.
func (c *changes) canPick() bool {
	return c.has && c.doc.whole && c.doc.key == c.sel && !c.diff.Empty()
}

// stageMarked moves the marked lines, or those at the cursor.
func (c *changes) stageMarked() {
	lines := c.diff.Marks()
	if len(lines) == 0 {
		lines = c.diff.CursorLines()
	}
	c.moveLines(lines)
}

// do runs what a button, a key or a menu of the view asks for.
func (c *changes) do(id string) bool {
	switch id {
	case actionStage, actionUnstage, actionDiscard: // they are about the selected entry
		if c.bring() {
			return true
		}
	}
	switch id {
	case actionStage, actionUnstage:
		c.toggleFile()
	case actionStageAll:
		c.stageAll(false)
	case actionNoneAll:
		c.stageAll(true)
	case actionDiscard:
		c.askDiscard()
	case actionLines:
		c.stageMarked()
	case actionHunk:
		c.moveLines(c.diff.HunkLines())
	case actionWrite:
		c.compose(false)
	case actionAmend:
		c.amend()
	default:
		return false
	}
	return true
}

func (c *changes) takeDiscard(msg tea.Msg) {
	if m, ok := msg.(discardMsg); ok && m.view == c {
		c.change(api.MethodGitDiscard, api.GitDiscard{GitAt: c.gitAt(), Path: m.path, Revision: m.revision, Confirm: true})
	}
}
