package ui

import (
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// cloneLines are the lines of git a job keeps.
const cloneLines = 100

// cloneJob is a clone that runs on a machine, or has failed and waits to be looked at.
type cloneJob struct {
	form      *cloneForm // what was asked, to show again after a failure
	c         *client.Client
	id        string
	name      string
	lines     []string
	percent   int
	cancelled bool
	failed    bool
	lost      bool // failed only because the connection ended
	adopted   bool // learned from the server, not started over this connection
}

// askClones asks every new connection once which clones run there.
func (m *Model) askClones() {
	for _, v := range m.views() {
		if v.State != machines.Connected || m.machine.clonesAsked[v.ID] == v.c || !v.c.Can(proto.CapGitClones) {
			continue
		}
		if m.machine.clonesAsked == nil {
			m.machine.clonesAsked = map[string]*client.Client{}
		}
		m.machine.clonesAsked[v.ID] = v.c
		v.c.Call(api.MethodGitClones, nil, decoded(func(res api.GitClones, err error) {
			if err == nil {
				m.adoptClones(v.ID, v.c, res.Clones)
			}
		}))
	}
}

// adoptClones takes over what runs on a machine, in place of what was followed over earlier connections to it.
func (m *Model) adoptClones(machine string, c *client.Client, runs []api.GitCloneRun) {
	stale := func(j *cloneJob) bool { return j.form.machine == machine && j.c != c && (!j.failed || j.lost) }
	if f, ok := m.pop.(*cloneForm); ok && f.job != nil && stale(f.job) {
		m.closePopup()
	}
	m.clones = slices.DeleteFunc(m.clones, stale)
	for _, run := range runs {
		if slices.ContainsFunc(m.clones, func(j *cloneJob) bool { return j.c == c && j.id == run.Job }) {
			continue
		}
		f := &cloneForm{machine: machine, address: field(run.Address), dir: field(run.Dir), name: field(run.Name),
			placed: true, named: true}
		j := &cloneJob{form: f, c: c, id: run.Job, name: run.Name, adopted: true}
		m.clones = append(m.clones, j)
		m.followClone(j, 0)
	}
	m.relayout()
}

// followClone reads the job until it ends, also while another machine or window shows.
func (m *Model) followClone(j *cloneJob, from int) {
	j.c.Call(api.MethodGitJobRead, api.GitJobRead{Job: j.id, From: from}, decoded(func(res api.GitJob, err error) {
		if !slices.Contains(m.clones, j) {
			return // a later connection has taken its place
		}
		if err != nil {
			j.lost = true
			m.cloneFailed(j, false, "The connection was lost: "+why(err)+
				". The clone goes on there and opens as a space when it is done.")
			return
		}
		j.lines = append(j.lines, res.Lines...)
		j.lines = j.lines[max(len(j.lines)-cloneLines, 0):]
		j.percent = res.Percent
		switch {
		case !res.Done:
			m.relayout()
			m.followClone(j, res.Next)
		case !res.Failed:
			m.cloned(j, res.Space)
		case j.cancelled && res.Leftover == "":
			m.dropClone(j)
			m.hintSay("Clone cancelled")
		default:
			note := []string{res.Hint}
			if res.Hint == "" && len(j.lines) > 0 {
				note = j.lines[max(len(j.lines)-3, 0):]
			}
			m.cloneFailed(j, res.Login, strings.Join(note, " "))
		}
	}))
}

// cloned shows the space of a finished clone, unless the user is busy with something else.
func (m *Model) cloned(j *cloneJob, space state.ID) {
	m.dropClone(j)
	if j.adopted || !m.free() || m.inFiles() {
		m.hintSay("Cloned " + j.name + ", and opened it as a space")
		return
	}
	m.hintSay("Cloned, and opened as a space")
	m.onMachine(j.form.machine, destination{}, func(m *Model) {
		m.client.Act(api.MethodSpaceSelect, api.Target{ID: space})
	})
}

// cloneFailed keeps the job and shows the window again with what was typed, at once if nothing else is open.
func (m *Model) cloneFailed(j *cloneJob, login bool, note string) {
	f := j.form
	j.failed, f.job, f.busy, f.login = true, j, false, login
	f.output, f.level, f.note = j.lines, look.LevelCritical, note
	if m.free() {
		m.show(f)
		return
	}
	m.hintRefused("Cloning " + j.name + " failed")
	m.relayout()
}

func (m *Model) dropClone(j *cloneJob) {
	m.clones = slices.DeleteFunc(m.clones, func(other *cloneJob) bool { return other == j })
	m.relayout()
}

func (m *Model) cancelClone(j *cloneJob) {
	j.cancelled = true
	j.c.Send(api.MethodGitJobCancel, api.GitJobRef{Job: j.id})
}

func (j *cloneJob) label() string {
	switch {
	case j.failed:
		return "Clone " + clean(j.name, false) + " failed"
	case j.percent > 0:
		return "Cloning " + clean(j.name, false) + " " + strconv.Itoa(j.percent) + "%"
	}
	return "Cloning " + clean(j.name, false)
}

// cloneLabel is what the status line says about clones, "" without one.
func (m *Model) cloneLabel() string {
	switch len(m.clones) {
	case 0:
		return ""
	case 1:
		return m.clones[0].label()
	}
	return strconv.Itoa(len(m.clones)) + " clones"
}

func (m *Model) statusCloning() statusPart {
	label := m.cloneLabel()
	if label == "" {
		return statusPart{}
	}
	style := look.Current().Accent
	if !slices.ContainsFunc(m.clones, func(j *cloneJob) bool { return !j.failed }) {
		style = behindStyle()
	}
	out := statusPart{action: statusClone, spans: []span{{" " + label + " ", style}}}
	out.at = Rect{Width: m.spansWidth(out.spans), Height: 1}
	return out
}

// showClones opens the only clone, or lists them.
func (m *Model) showClones() {
	switch len(m.clones) {
	case 0:
		m.hintSay("No repository is being cloned")
	case 1:
		m.showClone(m.clones[0])
	default:
		var entries []entry
		for _, j := range m.clones {
			entries = append(entries, entry{label: j.label(), as: "Clones", run: func(m *Model) { m.showClone(j) }})
		}
		m.openMenu(0, 0, nil, entries)
	}
}

// showClone shows the window of a failed clone, or what a running one does with the way to stop it.
func (m *Model) showClone(j *cloneJob) {
	if j.failed {
		m.show(j.form)
		return
	}
	name := j.form.machine
	if v, ok := m.viewOf(name); ok {
		name = m.placeName(v)
	}
	lines := []string{"On " + name + " into " + j.form.dir.String(), j.label()}
	if len(j.lines) > 0 {
		lines = append(lines, j.lines[len(j.lines)-1])
	}
	for i := range lines {
		lines[i] = clean(lines[i], false)
	}
	m.show(&dialog{
		title: "Clone repository", lines: lines, buttons: []string{"Cancel clone", "Close"},
		lost:  func(m *Model) bool { return !slices.Contains(m.clones, j) },
		picks: []func(*Model){func(m *Model) { m.cancelClone(j) }, nil},
	})
}
