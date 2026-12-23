package git

import (
	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const buttonClose = "close"

// job is an action that takes its time, or that failed and has output to read. It covers the view until it is closed.
type job struct {
	title   string
	running bool
	lines   []string // of git and the programs it ran, untrusted
	hint    string
	list    scroll
}

func (a *Area) drawJob(g *page, j *job) {
	g.text(a.styles, tui.StyleTitle, j.title)
	if j.running {
		g.text(a.styles, tui.StyleHint, "Running…")
		return
	}
	g.buttons(a.styles, look.Button{ID: buttonClose, Label: "Close"})
	if j.hint != "" {
		for _, l := range lines(j.hint, g.width) {
			g.lines = append(g.lines, a.styles.Render(tui.StyleWarn, l))
		}
	}
	var all []string
	for _, l := range j.lines {
		all = append(all, lines(l, g.width)...)
	}
	j.list.lay(g, len(all), 1)
	for i := j.list.top; i < len(all) && g.room() > 0; i++ {
		g.lines = append(g.lines, all[i])
	}
}

// jobKey takes the keys while a job covers the view.
func (a *Area) jobKey(msg tea.KeyPressMsg) (done bool) {
	p := a.at
	s := msg.String()
	if p.job.running {
		return s == "esc"
	}
	if by, ok := step(s, p.job.list.rows, p.job.list.total); ok {
		p.job.list.by(by)
		return false
	}
	if s == "esc" || s == "enter" {
		p.job = nil
	}
	return false
}

func (a *Area) jobGesture(g ui.Gesture) {
	switch {
	case g.Kind == ui.WheelStep:
		a.at.job.list.by(g.Steps * tui.WheelTextLines)
	case (g.Kind == ui.Click || g.Kind == ui.DoubleClick) && g.Button == ui.Left:
		if id, ok := a.clicked(g.LX, g.LY); ok && id == buttonClose {
			a.at.job = nil
		}
	}
}
