package files

import (
	"fmt"
	"io/fs"
	"path"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/treediff"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	treecompare "github.com/castrowithcee/qatlas-crew/internal/client/compare"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// sizeWidth is the width of the column of the sizes of a side.
const sizeWidth = 8

// cmpSigns tell the states apart without colors.
var cmpSigns = map[treediff.State]struct {
	sign  string
	style tui.TextStyle
}{
	treediff.Maybe:     {"…", tui.StyleHint},
	treediff.Different: {"≠", tui.StyleWarn},
	treediff.OnlyLeft:  {"←", tui.StyleOK},
	treediff.OnlyRight: {"→", tui.StyleActive},
	treediff.Same:      {"=", tui.StyleHint},
	treediff.Unread:    {"?", tui.StyleFail},
}

func (a *Area) viewCompare(g *page, c *comparing) {
	a.headed(g, c.headButtons(), func(room int) (string, []tui.Target) {
		back, targets := a.back("Back", room)
		return back + a.styles.Render(tui.StyleTitle, a.styles.Truncate("Compare", max(room-lipgloss.Width(back), 0))), targets
	})
	for _, side := range []struct{ label, value string }{
		{"left  ", c.left.Name + ":" + ui.FolderOf(c.left.At)}, {"right ", c.right.Name + ":" + ui.FolderOf(c.right.At)},
	} {
		room := max(g.width-len(side.label), 0)
		value := tui.Escape(side.value)
		g.lines = append(g.lines, a.styles.Render(tui.StyleHint, side.label)+a.title(value, room))
	}
	status := c.run.Status()
	c.chips(a.styles, g, status)
	if text, style := c.stand(status); text != "" {
		g.text(a.styles, style, text)
	}
	if c.note != "" {
		g.text(a.styles, tui.StyleWarn, c.note)
	}
	a.cmpRows(g, c, status)
}

// chips are the filters with their counts, the chosen one marked.
func (c *comparing) chips(styles tui.Styles, g *page, status treecompare.Status) {
	line, used := "", 0
	for i, f := range cmpFilters {
		n := 0
		for _, s := range f.states {
			n += status.Counts[s]
		}
		mark, style := "○ ", tui.StyleHint
		if i == c.filter {
			mark, style = "● ", tui.StyleActive
		}
		text := styles.Truncate(mark+f.name+" "+strconv.Itoa(n), g.width)
		w := lipgloss.Width(text)
		if used > 0 && used+2+w > g.width {
			g.lines = append(g.lines, line)
			line, used = "", 0
		}
		if used > 0 {
			line, used = line+"  ", used+2
		}
		g.targets = append(g.targets, tui.Target{Item: filterItem + strconv.Itoa(i), Rect: tui.Rect{X: used, Y: len(g.lines), Width: w, Height: 1}})
		line, used = line+styles.Render(style, text), used+w
	}
	g.lines = append(g.lines, line)
}

// stand says how far the comparison is, or why it ended early.
func (c *comparing) stand(s treecompare.Status) (string, tui.TextStyle) {
	switch s.State {
	case treecompare.Reading:
		return "Reading the folders…", tui.StyleHint
	case treecompare.Checking:
		return fmt.Sprintf("Comparing contents… %d %%", int(100*s.Share)), tui.StyleHint
	case treecompare.Stopped:
		return "Stopped, this is what was found so far.", tui.StyleWarn
	case treecompare.Failed:
		return "Not finished: " + compareProblem(s.Err), tui.StyleFail
	}
	return "", tui.StyleText
}

// cmpRows draws the entries that show, of which only those are fetched.
func (a *Area) cmpRows(g *page, c *comparing, status treecompare.Status) {
	total := c.total()
	g.lines = append(g.lines, a.cmpColumns(g.width, "", "name", "left", "right", tui.StyleHint))
	c.rows = g.room()
	c.at = max(min(c.at, total-1), 0)
	c.top = max(min(c.top, c.at, total-c.rows), c.at-c.rows+1, 0)
	if total == 0 {
		if status.State == treecompare.Done {
			g.text(a.styles, tui.StyleHint, "Nothing to show here.")
		}
		return
	}
	bar := look.Scrollbar{Total: total, Height: c.rows, Top: c.top}
	width := g.width
	if bar.Shown() {
		width--
		a.bars = append(a.bars, ui.Bar{X: width, Y: len(g.lines), Scrollbar: bar, Move: func(top int) {
			c.top = top
			c.at = max(min(c.at, top+c.rows-1), top)
		}})
	}
	some, _ := c.run.Entries(c.top+c.rows, cmpFilters[c.filter].states...)
	for i := c.top; i < len(some); i++ {
		line := a.cmpRow(some[i], width)
		if i == c.at {
			selected := look.Current().Selected
			line = selected.Styled(tui.Pad(ansi.Strip(line), width))
		}
		if bar.Shown() {
			line = tui.Pad(line, width) + bar.Cell(a.styles, i-c.top)
		}
		g.targets = append(g.targets, tui.Target{Item: strconv.Itoa(i), Rect: tui.Rect{Y: len(g.lines), Width: width, Height: 1}})
		g.lines = append(g.lines, line)
	}
}

func (a *Area) cmpRow(e treediff.Entry, width int) string {
	name, dir := path.Base(e.Path), path.Dir(e.Path)
	if dir != "." {
		name += "  " + dir
	}
	if e.State == treediff.Unread {
		name = "cannot be read: " + name
	}
	s := cmpSigns[e.State]
	return a.cmpColumns(width, a.styles.Render(s.style, s.sign), tui.Escape(name), sideSize(e, treediff.Left),
		sideSize(e, treediff.Right), tui.StyleText)
}

// cmpColumns lays out a row: the sign, the name and the sizes of both sides.
func (a *Area) cmpColumns(width int, sign, name, left, right string, style tui.TextStyle) string {
	room := max(width-2-2*(sizeWidth+1), 0)
	line := tui.Pad(sign, 2) + tui.Pad(a.styles.Render(style, a.styles.Truncate(name, room)), room)
	for _, size := range []string{left, right} {
		line += " " + a.styles.Render(tui.StyleHint, strings.Repeat(" ", max(sizeWidth-lipgloss.Width(size), 0))+size)
	}
	return ansi.Truncate(line, width, "")
}

// sideSize says what one side of an entry is.
func sideSize(e treediff.Entry, side int) string {
	missing := side == treediff.Left && e.State == treediff.OnlyRight || side == treediff.Right && e.State == treediff.OnlyLeft
	switch mode := e.Modes[side]; {
	case e.Errs[side] != nil:
		return "?"
	case missing:
		return "–"
	case mode.IsDir():
		return "folder"
	case mode&fs.ModeSymlink != 0:
		return "link"
	}
	return ui.SizeText(e.Sizes[side])
}
