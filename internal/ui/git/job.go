package git

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/ui"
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
	got      int  // lines so far, also those no longer kept
	rows     []ui.TextRow
}

// add puts the lines behind those before.
func (j *job) add(more []string) {
	j.lines, j.got = append(j.lines, more...), j.got+len(more)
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
	if j.running {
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
	wrapped := func(width int) (all []ui.TextRow) {
		for _, l := range j.lines {
			pieces := lines(l, width)
			seps := ui.WrapSeps(tui.Escape(strings.TrimRight(l, "\r")), pieces)
			for i, p := range pieces {
				all = append(all, ui.TextRow{Text: p, Sep: seps[i]})
			}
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
	j.rows = all
	g.entries(a.styles, &j.list, func() {
		for i := j.list.top; i < len(all) && g.room() > 0; i++ {
			g.lines = append(g.lines, all[i].Text)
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
	p := a.at
	j := p.job
	if g.Kind == ui.WheelStep {
		j.by(g.Steps * tui.WheelTextLines)
		return
	}
	width := a.drawn
	if j.list.bar().Shown() {
		width--
	}
	a.selectIn(selSource{
		stamp: func() selStamp { return a.stampOf(p.job, j.got, a.drawn, 0) },
		clip:  func(int) (int, int) { return 0, width },
		area: func() ui.TextArea {
			return ui.TextArea{
				Area: ui.Rect{Y: j.list.y, Width: width, Height: j.list.rows}, Top: j.list.top, Len: len(j.rows),
				Row: func(i int) ui.TextRow { return j.rows[i] }, Width: ansi.StringWidth,
			}
		},
	}, j.by, g)
}

// progressText writes the share of a line of progress before it.
func progressText(line string, percent int) string {
	if line == "" || percent <= 0 {
		return line
	}
	return "[" + strconv.Itoa(percent) + "%] " + line
}
