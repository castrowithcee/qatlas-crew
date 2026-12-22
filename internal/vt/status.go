package vt

import "go.mitchellh.com/libghostty"

// maxStatusApp is the longest program name in a status report.
const maxStatusApp = 32

// ProgramState is what a program says it is doing.
type ProgramState int

// Program states. StatusClear takes back what the program said before.
const (
	StatusClear ProgramState = iota
	StatusIdle               // also done and failed
	StatusWorking
	StatusBlocked
)

// ProgramStatus is a report of a program about itself (OSC 7501). App comes
// from the program and may be empty.
type ProgramStatus struct {
	State ProgramState
	App   string
}

// OnProgramStatus calls fn for every report a program makes about itself while
// Write runs, so fn must return quickly and not use the emulator. Reports about
// parts of its work are left out. From then on programs are also told that
// reports are welcome.
func (e *Emulator) OnProgramStatus(fn func(ProgramStatus)) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.term.SetEffectProgramStatus(func(_ *libghostty.Terminal, r libghostty.ProgramStatus) {
		if s, ok := programStatus(r); ok {
			fn(s)
		}
	})
}

func programStatus(r libghostty.ProgramStatus) (ProgramStatus, bool) {
	if r.ID != "" || len(r.App) > maxStatusApp {
		return ProgramStatus{}, false
	}
	s := ProgramStatus{App: r.App}
	switch r.State {
	case libghostty.ProgramStatusStateIdle, libghostty.ProgramStatusStateDone, libghostty.ProgramStatusStateError:
		s.State = StatusIdle
	case libghostty.ProgramStatusStateWorking:
		s.State = StatusWorking
	case libghostty.ProgramStatusStateBlocked:
		s.State = StatusBlocked
	case libghostty.ProgramStatusStateClear:
		s.State = StatusClear
	default:
		return ProgramStatus{}, false
	}
	return s, true
}
