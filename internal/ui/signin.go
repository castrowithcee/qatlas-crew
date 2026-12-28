// That a machine tells how an attempt went that a person asked for follows herdr
// (src/client/shell/machine_diagnostics.rs), Copyright herdr contributors,
// licensed under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package ui

import (
	"encoding/json"
	"errors"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// loginTabName bounds the name of a machine in that of its tab.
const loginTabName = 40

// login is a tab in which ssh asks for what it needs.
type login struct {
	client *client.Client // of this machine, when the tab was made
	pane   state.ID
	shown  *bool        // the state of the session has shown the pane
	next   func(*Model) // once the tab is gone
}

// loginAsk is a question whether to sign in to a machine.
type loginAsk struct {
	name, target string
	config       string // the ssh config file of its own, "" for none
	host         SetupHost
	why          error // why the connection failed
	tried        bool  // the user has tried before
	lost         func(*Model) bool
	under        overlay
	next         func(*Model) // to try the connection again
}

// needsPerson reports an error that ssh alone cannot get past.
func needsPerson(err error) bool {
	return errors.Is(err, remote.ErrAuthRequired) || errors.Is(err, remote.ErrHostKeyUnknown) || errors.Is(err, remote.ErrHostKeyChanged)
}

// askLogin offers a tab in which ssh asks for what it needs. qcrew sees nothing of
// it. Where a login there would not reach the connections of qcrew, the tab only
// serves to accept a new host key, for the rest it names the way outside.
func (m *Model) askLogin(a loginAsk) {
	d := &dialog{title: "Sign in to " + clean(a.name, false), lost: a.lost, under: a.under}
	newHost := errors.Is(a.why, remote.ErrHostKeyUnknown)
	switch {
	case errors.Is(a.why, remote.ErrHostKeyChanged):
		d.lines, d.buttons = textLines(a.why.Error()), []string{"Try again", "Close"}
		d.picks = []func(*Model){a.next, nil}
	case !a.host.Shares() && !newHost:
		d.lines = append(textLines(a.why.Error()), "",
			"Here ssh asks for a password with every connection, so qcrew cannot sign in for you. In a terminal outside of qcrew, make "+
				"'"+clean(remote.Command(a.config, a.target), false)+"' work without a question, for example with a key in your ssh agent.")
		d.buttons, d.picks = []string{"Try again", "Close"}, []func(*Model){a.next, nil}
	default:
		if a.tried {
			d.lines = append(textLines(a.why.Error()), "")
		}
		text := "ssh asks for the password in a tab of its own. qcrew never sees or keeps it."
		if newHost {
			text = "This machine is not known here yet. ssh shows the fingerprint of its host key in a tab of its own and asks you. " +
				"Accept it only if it is right."
			if a.host.Shares() {
				text += " A password is asked for there too, qcrew never sees or keeps it."
			}
		}
		d.lines, d.buttons = append(d.lines, text), []string{"Open tab", "Cancel"}
		d.accept = func(m *Model) { m.openLogin(a, newHost) }
	}
	m.show(d)
}

// openLogin opens the tab in the session of this machine, whichever shows.
func (m *Model) openLogin(a loginAsk, newHost bool) {
	command, env, err := a.host.Login(newHost)
	if err == nil && a.host.Shares() {
		command, err = remote.Held(command)
	}
	if err == nil && m.ownView().State != machines.Connected {
		err = errors.New("this machine is not connected")
	}
	if err != nil {
		m.informOver(a.under, "Sign in", err.Error())
		return
	}
	m.onMachine(machines.Own, destination{}, func(m *Model) {
		m.closePopup() // the settings, if it was started there
		space, group := m.currentGroup()
		c, shown := m.client.Client, false
		c.ActFor(api.MethodTabCreate, api.TabCreate{
			Space: space, Group: group, Name: "Sign in to " + m.method.Truncate(clean(a.name, false), loginTabName, "…"), Focus: true,
			Launch: api.Launch{Command: command, Env: env},
		}, func(res json.RawMessage, err error) {
			var made api.Created
			if err == nil {
				err = json.Unmarshal(res, &made)
			}
			if err != nil {
				m.hintRefused("Not possible: " + reasonOf(err))
				return
			}
			m.machine.setup.logins = append(m.machine.setup.logins, login{c, made.Pane, &shown, a.next})
		})
		c.Ordered(func() { shown = true })
	})
}

// signIn offers to sign in to a saved machine and then connects it. tried says
// that this is the second attempt.
func (m *Model) signIn(id string, under overlay, tried bool) {
	v, ok := m.viewOf(id)
	if !ok || v.State != machines.LoginNeeded {
		return
	}
	if !m.canSetUp() {
		m.informOver(under, "Sign in", v.Reason)
		return
	}
	lost, showed := moved(id, v.Target, v.SSHConfig), m.machine.now.ID == id
	m.askLogin(loginAsk{name: v.Name, target: v.Target, config: v.SSHConfig,
		host: m.side.Setup.Host(v.Target, v.SSHConfig), why: v.Err, tried: tried, lost: lost,
		under: under, next: func(m *Model) {
			switch {
			case lost(m):
			case showed && m.machine.now.ID == machines.Own: // back from the tab
				m.tryAgain(id)
				m.showMachine(id, destination{})
			default:
				m.tryAgain(id)
			}
		}})
}

// await has the next state of a machine told, which may not be listed yet.
func (m *Model) await(id string) {
	if m.machine.setup.asked == nil {
		m.machine.setup.asked = map[string]bool{}
	}
	m.machine.setup.asked[id] = false
}

// tryAgain connects a machine at once and tells how that went.
func (m *Model) tryAgain(id string) {
	m.reconnectMachine(id)
	m.await(id)
}

// renewMachine connects a machine anew, also one that is connected, and tells how that went.
func (m *Model) renewMachine(id string) {
	if m.machine.all != nil && m.machine.all.Renew(id) == nil {
		_ = m.followMachine()
		m.relayout()
		m.await(id)
	}
}

// followSetup goes on where something about the saved machines has happened
// beside the user interface.
func (m *Model) followSetup() {
	s := &m.machine.setup
	if s.job != nil && m.pop != overlay(s.job.dialog) {
		s.job.stop()
		s.job = nil
	}
	if len(s.logins) > 0 && m.free() {
		m.followLogins()
	}
	for id := range s.asked {
		m.followAsked(id)
	}
}

// followLogins goes on after a tab that is gone, one at a time.
func (m *Model) followLogins() {
	own, s := m.ownView(), &m.machine.setup
	if own.State != machines.Connected {
		return
	}
	i := slices.IndexFunc(s.logins, func(l login) bool {
		if l.client == own.c && !*l.shown {
			return false
		}
		return !slices.ContainsFunc(own.c.Spaces(), func(sp *state.Space) bool {
			return slices.ContainsFunc(sp.Tabs, func(t *state.Tab) bool { return t.Pane.ID == l.pane })
		})
	})
	if i >= 0 {
		next := s.logins[i].next
		s.logins = slices.Delete(s.logins, i, i+1)
		next(m)
	}
}

// followAsked tells how an attempt went that the user asked for. While something
// else is open, the state in the lists has to do.
func (m *Model) followAsked(id string) {
	asked := m.machine.setup.asked
	v, ok := m.viewOf(id)
	switch {
	case !ok && !asked[id]: // it was just added
		return
	case ok && v.State == machines.Connecting:
		asked[id] = true
		return
	}
	delete(asked, id)
	switch {
	case !ok:
	case v.State == machines.Connected:
		m.hintSay(machineName(v.Machine) + " is connected")
	case !m.free():
	case v.State == machines.LoginNeeded:
		m.signIn(id, nil, true)
	case v.State == machines.Outdated && id != machines.Own && m.canSetUp():
		m.show(&dialog{title: machineName(v.Machine), lines: textLines(v.Reason), buttons: []string{setUpLabel, "Close"},
			picks: []func(*Model){func(m *Model) { m.repairMachine(id, nil) }, nil}, lost: moved(id, v.Target, v.SSHConfig)})
	default:
		m.informOver(nil, "No connection to "+machineName(v.Machine), v.Reason)
	}
}
