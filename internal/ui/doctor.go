package ui

import (
	"context"
	"errors"
	"io"
	"maps"
	"runtime"
	"slices"

	tea "charm.land/bubbletea/v2"
	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-crew/internal/doctor"
)

// doctorWindow checks the setup of this machine and repairs it after a click on Fix. A check ends with its window.
// Repairs go on without it, and Model.repairing brings it back.
type doctorWindow struct {
	stop   context.CancelFunc
	busy   bool
	fixing bool      // from the first repair to the end of the check after it
	now    doctorMsg // how far it is
	report kit.Report
	// outcomes say how the repairs went that led to report.
	outcomes []string
	failed   string // why there is no report
	fixes    []kit.Finding
	listed   bool // the report names processes that the list of leftovers shows

	button string // the chosen one, by its label
	first  int    // the first line that shows

	Selection
}

// doctorMsg is a step of the work of a doctorWindow. The last one has the report or says why there is none.
type doctorMsg struct {
	of        *doctorWindow
	from      <-chan doctorMsg
	doing     string
	step, all int
	checking  bool // the repairs are over

	last     bool
	report   kit.Report
	outcomes []string
	failed   string
}

// next waits for the step after this one.
func (s doctorMsg) next() tea.Msg {
	if after, ok := <-s.from; ok {
		return after
	}
	return nil
}

func (s doctorMsg) fire(m *Model) {
	w := s.of
	w.now = s
	if s.last {
		w.busy, w.fixing, m.repairing = false, false, nil
		w.report, w.outcomes, w.failed = s.report, s.outcomes, s.failed
		w.fixes = doctor.Repairable(s.report)
		w.listed = m.listsLeftovers(s.report)
		w.first = 0
		w.ClearSelection()
	} else {
		m.later = append(m.later, s.next)
	}
	m.relayout()
}

func (m *Model) showDoctor() {
	if m.repairing != nil {
		m.show(m.repairing)
		return
	}
	w := &doctorWindow{}
	m.show(w)
	w.start(m, nil)
}

// start repairs what the user said yes to, if anything, and then checks everything.
func (w *doctorWindow) start(m *Model, fixes []kit.Finding) {
	ctx, stop := context.WithCancel(context.Background())
	w.stop, w.busy, w.fixing, w.first = stop, true, len(fixes) > 0, 0
	w.ClearSelection()
	if w.fixing {
		m.repairing = w
	}
	steps := make(chan doctorMsg)
	w.now = doctorMsg{of: w, from: steps}
	work := doctorWork{deps: m.side.Doctor, facts: m.terminalFacts(), send: func(s doctorMsg) {
		if ctx.Err() != nil {
			return // a reader may still wait
		}
		s.of, s.from = w, steps
		select {
		case steps <- s:
		case <-ctx.Done():
		}
	}}
	go func() {
		defer stop()
		defer close(steps)
		work.run(ctx, fixes)
	}()
	m.later = append(m.later, w.now.next)
	m.relayout()
}

// finishRepairs waits for the repairs that still run once the user interface has ended, for half of one could leave a
// session without a server. Nobody sees the check after them, so it is cut short.
func (m *Model) finishRepairs(say io.Writer) {
	w := m.repairing
	if w == nil {
		return
	}
	if w.now.checking {
		w.stop()
	}
	_, _ = io.WriteString(say, "Finishing the repairs of Doctor.\n")
	for s := range w.now.from {
		if s.checking {
			w.stop()
		}
	}
	m.repairing = nil
}

// terminalFacts is what the terminal has told since the start.
func (m *Model) terminalFacts() doctor.TerminalFacts {
	var images *tea.ImageProtocol
	if known := m.images.protocol; known != tea.ImageProtocolAuto {
		images = &known
	}
	return doctor.NewTerminalFacts(runtime.GOOS, m.colors.profile, images, m.kbd.extended)
}

// doctorWork runs beside the user interface and only talks to it through send.
type doctorWork struct {
	deps  func() (doctor.Deps, error)
	facts doctor.TerminalFacts
	send  func(doctorMsg)
}

func (k doctorWork) run(ctx context.Context, fixes []kit.Finding) {
	failed := map[string]error{}
	for i, f := range fixes {
		k.send(doctorMsg{doing: f.Repair.Summary, step: i, all: len(fixes)})
		maps.Copy(failed, doctor.Repair(ctx, []kit.Finding{f}))
	}
	report, err := k.check(ctx)
	out := doctorMsg{last: true, report: report, outcomes: doctor.Outcomes(fixes, failed, report)}
	if err != nil {
		out.failed = err.Error()
	}
	k.send(out)
}

func (k doctorWork) check(ctx context.Context) (kit.Report, error) {
	if k.deps == nil {
		return kit.Report{}, errors.New("this qcrew cannot do it")
	}
	d, err := k.deps()
	if err != nil {
		return kit.Report{}, err
	}
	d.Terminal = func(context.Context) (doctor.TerminalFacts, error) { return k.facts, nil }
	d.Started = func(title string, step, all int) {
		k.send(doctorMsg{checking: true, doing: "Checking " + title, step: step, all: all})
	}
	checks, err := doctor.New(d)
	if err != nil {
		return kit.Report{}, err
	}
	return checks.Run(ctx)
}

// severities are all of them, what needs the user first.
var severities = []kit.Severity{kit.SeverityError, kit.SeverityWarning, kit.SeverityUnchecked, kit.SeverityInfo, kit.SeverityOK}

// byArea groups the findings by area. In an area, and among them, the worst comes first.
func byArea(all []kit.Finding) (out [][]kit.Finding) {
	place := func(f kit.Finding) int { return slices.Index(severities, f.Severity) }
	at := map[string]int{}
	for _, f := range all {
		i, ok := at[f.Area]
		if !ok {
			i = len(out)
			at[f.Area], out = i, append(out, nil)
		}
		out[i] = append(out[i], f)
	}
	for _, area := range out {
		slices.SortStableFunc(area, func(a, b kit.Finding) int { return place(a) - place(b) })
	}
	slices.SortStableFunc(out, func(a, b []kit.Finding) int { return place(a[0]) - place(b[0]) })
	return out
}
