package git

import (
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	buttonClose  = "close"
	buttonCancel = "cancel"
)

// maxJobLines are the lines of a job that are kept.
const maxJobLines = 1000

// job is an action that takes its time, or that failed and has output to read. It covers the view until it is closed.
type job struct {
	title    string
	running  bool
	id       string   // of the server, empty where it cannot be cancelled
	lines    []string // of git and the programs it ran, untrusted
	progress string   // the latest line of progress, untrusted
	hint     string
	list     scroll
	up       bool // the person has scrolled away from the end
}

// add puts the lines behind those before.
func (j *job) add(more []string) {
	j.lines = append(j.lines, more...)
	if over := len(j.lines) - maxJobLines; over > 0 {
		j.lines = slices.Delete(j.lines, 0, over)
	}
}

func (j *job) by(n int) {
	j.list.by(n)
	j.up = j.list.top < j.list.total-j.list.rows
}

func (a *Area) drawJob(g *page, j *job) {
	g.text(a.styles, tui.StyleTitle, j.title)
	switch {
	case !j.running:
		g.buttons(a.styles, look.Button{ID: buttonClose, Label: "Close"})
	case j.id != "":
		g.buttons(a.styles, look.Button{ID: buttonCancel, Label: "Cancel"})
		g.text(a.styles, tui.StyleHint, "Running…")
	default:
		g.text(a.styles, tui.StyleHint, "Running…")
	}
	if j.hint != "" {
		for _, l := range lines(j.hint, g.width) {
			g.lines = append(g.lines, a.styles.Render(tui.StyleWarn, l))
		}
	}
	if j.progress != "" {
		g.text(a.styles, tui.StyleHint, j.progress)
	}
	wrapped := func(width int) (all []string) {
		for _, l := range j.lines {
			all = append(all, lines(l, width)...)
		}
		return all
	}
	all := wrapped(g.width)
	j.list.lay(g, len(all), 1)
	if j.list.bar().Shown() {
		all = wrapped(g.width - 1)
		j.list.lay(g, len(all), 1)
	}
	if j.running && !j.up {
		j.list.by(len(all))
	}
	g.entries(a.styles, &j.list, func() {
		for i := j.list.top; i < len(all) && g.room() > 0; i++ {
			g.lines = append(g.lines, all[i])
		}
	}, func() { j.by(0) })
}

// jobKey takes the keys while a job covers the view.
func (a *Area) jobKey(msg tea.KeyPressMsg) (done bool) {
	j := a.at.job
	s := msg.String()
	if by, ok := step(s, j.list.rows, j.list.total); ok {
		j.by(by)
		return false
	}
	switch {
	case j.running && s == "c":
		a.cancel(j)
	case j.running:
		return s == "esc"
	case s == "esc" || s == "enter":
		a.at.job = nil
	}
	return false
}

func (a *Area) jobGesture(g ui.Gesture) {
	j := a.at.job
	switch {
	case g.Kind == ui.WheelStep:
		j.by(g.Steps * tui.WheelTextLines)
	case (g.Kind == ui.Click || g.Kind == ui.DoubleClick) && g.Button == ui.Left:
		switch id, _ := a.clicked(g.LX, g.LY); {
		case id == buttonClose && !j.running:
			a.at.job = nil
		case id == buttonCancel && j.running:
			a.cancel(j)
		}
	}
}

// progressText writes the share of a line of progress before it.
func progressText(line string, percent int) string {
	if line == "" || percent <= 0 {
		return line
	}
	return "[" + strconv.Itoa(percent) + "%] " + line
}
