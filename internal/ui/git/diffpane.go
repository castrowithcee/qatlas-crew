package git

import (
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// drawDiff draws the diff of the selected entry into g, which starts at column
// x of the area, under its title.
func (p *pane) drawDiff(g *page, x, width int, title string, back bool, more ...look.Button) {
	p.diff.SetStyles(p.a.styles)
	p.diff.Arrange(width)
	var buttons []look.Button
	if back {
		buttons = append(buttons, look.Button{ID: buttonBack, Label: "Back"})
	}
	if !p.diff.Empty() {
		buttons = append(buttons, look.Button{ID: buttonNext, Label: "Next change"})
		if p.diff.CanSplit() {
			label := "Side by side"
			if p.diff.Split() {
				label = "Below each other"
			}
			buttons = append(buttons, look.Button{ID: buttonSplit, Label: label})
		}
	}
	buttons = append(buttons, more...)
	if len(buttons) > 0 {
		g.buttons(p.a.styles, buttons...)
	}
	g.lines = append(g.lines, p.a.styles.Render(tui.StyleTitle, p.a.styles.TruncateLeft(tui.Escape(title), width)))
	for _, note := range p.doc.notes {
		g.text(p.a.styles, tui.StyleWarn, note)
	}
	switch {
	case p.doc.message != "":
		g.text(p.a.styles, tui.StyleHint, p.doc.message)
	case p.doc.revision == "":
		g.text(p.a.styles, tui.StyleHint, "Loading…")
	}
	if p.diff.Empty() {
		return
	}
	p.diffX, p.diffW, p.diffTop, p.diffRows = x, width, len(g.lines), g.room()
	g.lines = append(g.lines, p.diff.Draw(width, g.room())...)
}

// diffKey moves the diff.
func (p *pane) diffKey(s string) {
	switch s {
	case "up", "k":
		p.diff.Scroll(-1)
	case "down", "j":
		p.diff.Scroll(1)
	case "pgup":
		p.diff.Page(-1)
	case "pgdown", "space":
		p.diff.Page(1)
	case "home":
		p.diff.First()
	case "end":
		p.diff.Last()
	case "left":
		p.diff.Sideways(-1)
	case "right":
		p.diff.Sideways(1)
	}
}

// hunkKey takes the keys of the diff that work from the list too.
func (p *pane) hunkKey(s string) bool {
	switch s {
	case "n":
		p.diff.NextHunk(1)
	case "p":
		p.diff.NextHunk(-1)
	case "v":
		p.diff.Toggle()
	default:
		return false
	}
	return true
}

func (p *pane) onDiff(x, y int) bool {
	return p.diffW > 0 && x >= p.diffX && x < p.diffX+p.diffW && y >= p.diffTop && y < p.diffTop+p.diffRows
}

// drag moves the scrollbar of the diff where it was taken.
func (p *pane) drag(g ui.Gesture) {
	if p.diffW > 0 && p.diff.OnBar(g.StartX-p.diffX-g.X+g.LX) && g.StartY-g.Y+g.LY >= p.diffTop {
		p.diff.Drag(g.LY - p.diffTop)
	}
}

// clickDiff takes a click on the diff.
func (p *pane) clickDiff(x, y int) {
	if p.onDiff(x, y) {
		p.inDiff = true
		if p.diff.OnBar(x - p.diffX) {
			p.diff.Drag(y - p.diffTop)
		}
	}
}

// diffChoices are the entries of a menu that are about the diff.
func (p *pane) diffChoices(choice func(label, do string) ui.Choice) (choices []ui.Choice) {
	if p.diff.Empty() {
		return nil
	}
	choices = append(choices, choice("Next change", buttonNext))
	if p.diff.CanSplit() {
		label := "Side by side"
		if p.diff.Split() {
			label = "Below each other"
		}
		choices = append(choices, choice(label, buttonSplit))
	}
	return choices
}

// pressDiff does what a button of the diff says.
func (p *pane) pressDiff(id string) {
	switch id {
	case buttonNext:
		p.diff.NextHunk(1)
	case buttonSplit:
		p.diff.Toggle()
	}
}
