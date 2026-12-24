package files

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// around is how many equal lines are shown next to a difference.
	around = 3
	// shiftBy is how far a step to the side moves.
	shiftBy = 8
)

// compare shows the file on disk beside the text of the editor, line by line.
type compare struct {
	lines        []diffLine
	message      string // instead of the lines
	first, shift int
	page         int // the rows of the last drawing
}

// newCompare compares the file as it is now with the text of the editor.
func (a *Area) newCompare(b *buffer) *compare {
	if b.disk.Status != api.FileText {
		return &compare{message: "The file on disk is binary or too large to compare."}
	}
	text, _ := b.editor.Snapshot()
	lines := hunks(diffLines(strings.SplitAfter(b.disk.Text, "\n"), strings.SplitAfter(text, "\n")))
	if len(lines) == 0 {
		return &compare{message: "The texts are the same."}
	}
	return &compare{lines: lines}
}

// hunks leaves out the equal lines that are far from every difference.
func hunks(all []diffLine) (out []diffLine) {
	near := make([]bool, len(all))
	for i, l := range all {
		if l.sign == ' ' {
			continue
		}
		for j := max(i-around, 0); j < min(i+around+1, len(all)); j++ {
			near[j] = true
		}
	}
	skipped := false
	for i, l := range all {
		switch {
		case !near[i] || l.text == "":
			skipped = true
		default:
			if skipped && len(out) > 0 {
				out = append(out, diffLine{sign: '~'})
			}
			skipped = false
			out = append(out, l)
		}
	}
	return out
}

// shown is a line as it is drawn. A missing line break matters only where the
// lines differ.
func (l diffLine) shown() string {
	if l.sign == '~' {
		return "..."
	}
	text, broken := strings.CutSuffix(l.text, "\n")
	text = tui.Escape(strings.ReplaceAll(text, "\t", "    "))
	if !broken && l.sign != ' ' {
		text += " (no line break)"
	}
	return string(l.sign) + " " + text
}

var signs = map[byte]tui.TextStyle{'-': tui.StyleFail, '+': tui.StyleOK, ' ': tui.StyleText, '~': tui.StyleHint}

func (a *Area) viewCompare(g *page, c *compare) {
	g.text(a.styles, tui.StyleHint, "- on disk  + yours")
	if c.message != "" {
		g.text(a.styles, tui.StyleHint, c.message)
		return
	}
	c.page = g.room()
	c.first = max(min(c.first, len(c.lines)-c.page), 0)
	bar := look.Scrollbar{Total: len(c.lines), Height: c.page, Top: c.first}
	width := g.width
	if bar.Shown() {
		width--
		a.bars = append(a.bars, ui.Bar{X: width, Y: len(g.lines), Scrollbar: bar, Move: func(top int) { c.first = top }})
	}
	for y, l := range c.lines[c.first:min(c.first+c.page, len(c.lines))] {
		text := l.shown()
		if c.shift > 0 && len(text) > 2 {
			text = text[:2] + ansi.TruncateLeft(text[2:], c.shift, "")
		}
		line := a.styles.Render(signs[l.sign], a.styles.Truncate(text, width))
		if bar.Shown() {
			line = tui.Pad(line, width) + bar.Cell(a.styles, y)
		}
		g.lines = append(g.lines, line)
	}
}

func (c *compare) scroll(by int) { c.first = max(c.first+by, 0) } // the drawing holds it back

func (c *compare) sideways(by int) { c.shift = max(c.shift+by*shiftBy, 0) }

func (a *Area) compareKey(b *buffer, msg tea.KeyPressMsg, back bool) {
	c := b.compare
	page := max(c.page-1, 1)
	switch {
	case back:
		b.compare = nil
	case msg.Code == tea.KeyUp:
		c.scroll(-1)
	case msg.Code == tea.KeyDown:
		c.scroll(1)
	case msg.Code == tea.KeyPgUp:
		c.scroll(-page)
	case msg.Code == tea.KeyPgDown:
		c.scroll(page)
	case msg.Code == tea.KeyHome:
		c.first = 0
	case msg.Code == tea.KeyEnd:
		c.first = len(c.lines)
	case msg.Code == tea.KeyLeft:
		c.sideways(-1)
	case msg.Code == tea.KeyRight:
		c.sideways(1)
	}
}
