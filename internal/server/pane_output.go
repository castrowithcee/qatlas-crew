package server

import (
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// taken is what came of some output.
type taken struct {
	vt.Output
	reports   []vt.ProgramStatus
	held, alt bool
}

// take feeds the emulator and all who follow the output. It reports false if
// there is no emulator any more.
func (p *pane) take(b []byte) (taken, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.emu == nil {
		return taken{}, false
	}
	out := p.emu.Write(b)
	p.signals.Write(b)
	p.auto.log.write(b)
	p.auto.wake()
	reports := p.reports
	p.reports = nil
	p.dirty = true
	p.trail.add(len(b), reports)
	switch {
	case !out.Synchronized:
		p.heldUntil = time.Time{}
	case p.heldUntil.IsZero():
		p.heldUntil = time.Now().Add(maxHold)
		time.AfterFunc(maxHold, p.show)
	}
	return taken{out, reports, p.held(), p.emu.Modes().Alternate}, true
}

// note keeps the title and the directory a program tells.
func (p *pane) note(e vt.Event) {
	p.setInfo(func(i *api.Pane) {
		switch {
		case e.Kind == vt.EventTitle:
			i.Title = cleanText(e.Value, maxTitle)
		case e.Kind == vt.EventDir && validDir(e.Value):
			i.Dir, p.reportedDir = e.Value, e.Value
		}
	})
}
