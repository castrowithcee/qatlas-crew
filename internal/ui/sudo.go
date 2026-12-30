package ui

import (
	"cmp"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
)

// SudoHost is the part of Host that opens sudo.
type SudoHost interface {
	// WithSudo runs u once sudo is open on the connection of the area, asking for it first if it is not.
	WithSudo(u Unlock)
}

// Unlock is one thing that waits for sudo. Exactly one of Run and Fail is called.
type Unlock struct {
	About, Verb string      // About is the line that names it, which may hold untrusted names
	Wanted      func() bool // it is still on the screen, nil for something that is not about that
	// Run does it with sudo. fresh says that sudo was just opened for it, so that it is not asked for again.
	Run  func(fresh bool)
	Fail func(why string) // why is empty if the user gave up
}

// sudoWait is an Unlock on its connection.
type sudoWait struct {
	Unlock
	client *client.Client
	lost   func() bool // nobody waits for it any more
}

// sudoQueue has at most one question at a time, for all machines.
type sudoQueue struct {
	asks  *sudoWait // for which sudo is being opened, nil for none
	waits []*sudoWait
	later []func() // questions of askSecret that wait for the end of the one on the screen
}

func (h areaHost) WithSudo(u Unlock) {
	if h.gone() {
		u.Fail("")
		return
	}
	c := h.view().c
	h.m.withSudo(&sudoWait{Unlock: u, client: c, lost: func() bool { return h.gone() || h.view().c != c }})
}

// withSudoOn is WithSudo for the frame, about any machine.
func (m *Model) withSudoOn(c *client.Client, u Unlock) {
	m.withSudo(&sudoWait{Unlock: u, client: c, lost: func() bool { _, live := m.undoMachine(c); return !live }})
}

func (m *Model) withSudo(w *sudoWait) {
	switch {
	case w.lost():
		w.Fail("")
	case w.client.Sudo.Usable():
		w.Run(false)
	case m.sudo.asks != nil:
		m.sudo.waits = append(m.sudo.waits, w)
	default:
		m.sudo.asks = w
		keep := ""
		if m.side.SudoKeep != nil {
			keep = m.side.SudoKeep()
		}
		w.client.StartSudo(cmp.Or(keep, api.SudoFiveMinutes), m.sudoSays(w))
	}
}

// sudoSays takes what sudo does next for w.
func (m *Model) sudoSays(w *sudoWait) func(api.SudoState, error) {
	return func(s api.SudoState, err error) {
		if m.sudo.asks != w {
			return // it was lost meanwhile
		}
		switch {
		case err != nil:
			if one, live := m.undoMachine(w.client); live && refusedWith(err, api.CodeUnknownMethod) {
				m.tellOutdated(one.ID, "Using sudo")
			}
			m.sudoFails(w, sudoFailure(err))
		case s.Status == api.SudoOpen:
			w.client.Sudo.Take(s)
			w.Run(true)
			if s.Keep == api.SudoOnce {
				w.client.Sudo.Open = false
			}
			m.nextSudo()
		case s.Status != api.SudoAsksPassword && s.Status != api.SudoAsksConsent:
			m.sudoFails(w, "sudo was not opened")
		case w.lost() || w.Wanted != nil && !w.Wanted():
			m.giveUpSudo(w)
		default:
			m.askSudo(w, s)
		}
	}
}

func (m *Model) sudoFails(w *sudoWait, why string) {
	if m.sudo.asks == w {
		w.Fail(why)
		m.nextSudo()
	}
}

// giveUpSudo ends the question of sudo for w.
func (m *Model) giveUpSudo(w *sudoWait) {
	if m.sudo.asks == w {
		w.client.StopSudo(func(error) {})
		m.sudoFails(w, "")
	}
}

// nextSudo goes on with what waits. It needs no question if sudo is open by now.
func (m *Model) nextSudo() {
	m.sudo.asks = nil
	for m.sudo.asks == nil && len(m.sudo.waits) > 0 {
		next := m.sudo.waits[0]
		m.sudo.waits = m.sudo.waits[1:]
		m.withSudo(next)
	}
	m.relayout()
}

// dropSudo gives up what nobody waits for any more.
func (m *Model) dropSudo() {
	if w := m.sudo.asks; w != nil && m.secret == nil && w.lost() {
		m.giveUpSudo(w)
	}
}

func sudoFailure(err error) string {
	switch {
	case refusedWith(err, api.CodeSudoWrong):
		return "sudo did not take the password"
	case refusedWith(err, api.CodeUnknownMethod):
		return "the server on that machine is too old for sudo"
	}
	return whyNot(err)
}

var keepWords = map[string]string{
	api.SudoOnce: "for this only", api.SudoFiveMinutes: "for 5 minutes",
	api.SudoFifteenMinutes: "for 15 minutes", api.SudoConnection: "until you disconnect",
}

func (m *Model) askSudo(w *sudoWait, s api.SudoState) {
	one, _ := m.undoMachine(w.client)
	q := secretQuestion{
		title: "Password for sudo", accept: w.Verb, lost: w.lost,
		lines:  []string{w.About, "Sudo stays open " + keepWords[s.Keep] + "."},
		answer: func(secret []byte) { w.client.AnswerSudo(secret, m.sudoSays(w)) },
		cancel: func() { m.giveUpSudo(w) },
	}
	if s.Again {
		q.problem = "Wrong password, try again."
	}
	if s.Status == api.SudoAsksConsent {
		q.title, q.noInput = "Use sudo?", true
		q.lines = append(q.lines, "sudo needs no password here.")
	}
	m.askSecret(m.placeName(&machineView{one, w.client}), q)
}
