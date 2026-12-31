package files

import (
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

const (
	blameID     = 7  // of the hash
	blameDate   = 10 // of the date
	blameAuthor = 10
	// blameWide is the width from which date and author show beside the hash.
	blameWide = 70
	// blameMark is the mark column of the kit view, before its line numbers.
	blameMark = 2
)

// The entries of the menu of a line.
const (
	lineShow   = "show"
	lineBefore = "before"
	lineHash   = "hash"
)

type blameMsg struct {
	version *blameVersion
	line    int
	what    string
}

// blameRows is what of the last drawing the mouse acts on.
type blameRows struct {
	at    tui.Rect // of the rows of the text
	lines []int    // of each row, -1 for none
}

// viewBlame draws the text with the commit of each line before it.
func (f *File) viewBlame(g *page, d *document, styles tui.Styles) {
	v := f.version()
	gutter := blameID + 1
	wide := g.width >= blameWide
	if wide {
		gutter += blameDate + 1 + blameAuthor + 1
	}
	view := d.view
	if !view.LineNumbers() {
		view.Act(tui.ActionTextNumbers)
	}
	width, room := max(g.width-gutter, 1), g.room()
	out, targets := view.View(styles, width, room)
	if d.jump() {
		out, targets = view.View(styles, width, room)
	}
	rows := strings.Split(out, "\n")
	digits := len(strconv.Itoa(max(view.Len(), 1)))
	f.rows = blameRows{at: tui.Rect{Y: len(g.lines), Width: g.width, Height: len(rows)}}
	var marks []tui.Target
	last, seen := -1, false
	for i, row := range rows {
		line := -1
		if n, err := strconv.Atoi(strings.TrimSpace(ansi.Cut(ansi.Strip(row), blameMark, blameMark+digits))); err == nil {
			line = n - 1
		}
		f.rows.lines = append(f.rows.lines, line)
		cell := ""
		if c := f.commitOfLine(line); c != nil {
			// A commit shows with its first line, and again at the top of the screen.
			if n := v.found.Lines[line]; !seen || n != last {
				cell = f.details(c, wide)
				marks = append(marks, tui.Target{Rect: tui.Rect{Y: i, Width: blameID, Height: 1}, Zone: tui.ZoneRows,
					Item: "blame " + strconv.Itoa(line), Tip: tui.Escape(c.Subject)})
				last, seen = n, true
			}
		}
		rows[i] = cell + strings.Repeat(" ", max(gutter-lipgloss.Width(cell), 0)) + row
	}
	g.body(strings.Join(rows, "\n"), append(tui.OffsetTargets(targets, gutter, 0), marks...))
}

// details are the hash, the date and the author of a commit.
func (f *File) details(c *api.GitBlameCommit, wide bool) string {
	if strings.Trim(c.ID, "0") == "" {
		return f.styles.Render(tui.StyleHint, "not yet")
	}
	out := f.styles.Render(tui.StyleWarn, tui.Escape(c.ID[:min(len(c.ID), blameID)]))
	if wide {
		out += " " + f.styles.Render(tui.StyleHint, time.UnixMilli(c.When).Local().Format("2006-01-02")) +
			" " + f.styles.Truncate(tui.Escape(c.Author), blameAuthor)
	}
	return out
}

// lineAt is the line of the row at y, -1 for none.
func (f *File) lineAt(y int) int {
	if i := y - f.rows.at.Y; f.blame != nil && i >= 0 && i < len(f.rows.lines) {
		return f.rows.lines[i]
	}
	return -1
}

// blameGesture takes a click on a commit and the menu of a line.
func (f *File) blameGesture(g ui.Gesture) bool {
	line := f.lineAt(g.LY)
	switch {
	case line < 0 || f.Editing():
		return false
	case g.Kind == ui.LongPress || g.Kind == ui.Click && g.Button == ui.Right:
		f.lineMenu(g.LX, g.LY, line)
	case g.Kind == ui.Click && g.Button == ui.Left && g.LX < blameID && f.commitOfLine(line) != nil:
		if f.space == "" { // git shows a commit for the folder of a space only
			f.lineMenu(g.LX, g.LY, line)
			return true
		}
		f.showCommit(line)
	default:
		return false
	}
	return true
}

func (f *File) lineMenu(x, y, line int) {
	if f.commitOfLine(line) == nil {
		return
	}
	choice := func(label, what string) ui.Choice {
		return ui.Choice{Label: label, Msg: blameMsg{f.version(), line, what}}
	}
	choices := []ui.Choice{choice("Before this commit", lineBefore), choice("Copy hash", lineHash)}
	if f.space != "" {
		choices = append([]ui.Choice{choice("Show commit", lineShow)}, choices...)
	}
	f.host.OpenMenu(x, y, choices)
}

func (f *File) chosen(msg blameMsg) {
	c := f.commitOfLine(msg.line)
	if msg.version != f.version() || c == nil {
		return
	}
	switch msg.what {
	case lineShow:
		f.showCommit(msg.line)
	case lineBefore:
		f.before(msg.line)
	case lineHash:
		if strings.Trim(c.ID, "0") == "" {
			f.say("This line is not committed yet.")
			return
		}
		f.host.Copy(c.ID)
	}
}

func (f *File) showCommit(line int) {
	c := f.commitOfLine(line)
	if strings.Trim(c.ID, "0") == "" {
		f.say("This line is not committed yet.")
		return
	}
	f.host.ShowCommit(ui.CommitShown{Repo: f.version().found.Repo, ID: c.ID, Subject: c.Subject})
}

// say tells why an action on a line did nothing.
func (f *File) say(why string) {
	f.host.Ask(ui.Question{Title: "Blame", Lines: []string{why}, Choices: []ui.Choice{{Label: "Close"}}})
}

// blameNote says how the commits stand, above the text.
func (f *File) blameNote(g *page) {
	v := f.version()
	switch {
	case v.why != "":
		g.text(f.styles, tui.StyleHint, v.why)
	case v.phase != blameDone && len(v.found.Lines) == 0:
		g.text(f.styles, tui.StyleHint, "Loading commits…")
	}
	if v.found.Cut {
		g.text(f.styles, tui.StyleHint, "Blame covers the first "+strconv.Itoa(len(v.found.Lines))+" lines.")
	}
	if v.found.Shallow {
		g.text(f.styles, tui.StyleHint, "Shallow clone: the older history is missing.")
	}
}
