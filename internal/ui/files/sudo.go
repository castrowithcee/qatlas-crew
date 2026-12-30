package files

import (
	"errors"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// keyEndSudo ends sudo at once, wherever the area is.
const keyEndSudo = "ctrl+l"

// unlock is one thing that waits for sudo.
type unlock struct {
	about, verb string         // about is the line that names it
	on          *client.Client // what belongs to an older connection is dropped
	wanted      func() bool    // it is still on the screen
	// run does it with sudo. fresh says that sudo was just opened for it, so that it is not asked for again.
	run  func(fresh bool)
	fail func(why string) // why is empty if the user gave up
}

type sudoAnswerMsg struct {
	u      *unlock
	secret []byte
}

type sudoCancelMsg struct{ u *unlock }

// sudoOpen reports that requests can use sudo without a question.
func (a *base) sudoOpen() bool {
	if a.client.Sudo.Open && !a.client.Sudo.Until.IsZero() && !a.now().Before(a.client.Sudo.Until) {
		a.client.Sudo.Open = false
	}
	return a.client.Sudo.Open
}

func (a *base) keep() string {
	if a.SudoKeep == nil {
		return api.SudoFiveMinutes
	}
	return a.SudoKeep()
}

// codeOf is the error code of the server, "" without one.
func codeOf(err error) string {
	var e *proto.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// withSudo runs u once sudo is open, asking for it first if it is not.
func (a *base) withSudo(u *unlock) {
	u.on = a.client
	if a.sudoOpen() {
		u.run(false)
		return
	}
	a.client.StartSudo(a.keep(), func(s api.SudoState, err error) { a.sudoSays(u, s, err) })
}

// sudoSays takes what sudo does next.
func (a *base) sudoSays(u *unlock, s api.SudoState, err error) {
	if u.on != a.client {
		return
	}
	switch {
	case err != nil:
		if codeOf(err) == api.CodeUnknownMethod {
			a.host.Outdated("Using sudo")
		}
		u.fail(sudoFailure(err))
	case s.Status == api.SudoOpen:
		a.opened(s)
		u.run(true)
		if s.Keep == api.SudoOnce {
			a.client.Sudo.Open = false
		}
	case s.Status != api.SudoAsksPassword && s.Status != api.SudoAsksConsent:
		u.fail("sudo was not opened")
	case !u.wanted():
		a.stopSudo()
	default:
		a.askSudo(u, s)
	}
}

// opened takes over an open sudo.
func (a *base) opened(s api.SudoState) {
	a.client.Sudo.Open, a.client.Sudo.Until = true, time.Time{}
	if s.LeftMS > 0 {
		a.client.Sudo.Until = a.now().Add(time.Duration(s.LeftMS) * time.Millisecond)
	}
}

func sudoFailure(err error) string {
	switch codeOf(err) {
	case api.CodeSudoWrong:
		return "sudo did not take the password"
	case api.CodeUnknownMethod:
		return "the server on that machine is too old for sudo"
	}
	return reason(err)
}

var keepWords = map[string]string{
	api.SudoOnce: "for this only", api.SudoFiveMinutes: "for 5 minutes",
	api.SudoFifteenMinutes: "for 15 minutes", api.SudoConnection: "until you disconnect",
}

func (a *base) askSudo(u *unlock, s api.SudoState) {
	q := ui.SecretQuestion{
		Title: "Password for sudo", Accept: u.verb,
		Lines:  []string{u.about, "Sudo stays open " + keepWords[s.Keep] + "."},
		Answer: func(secret []byte) tea.Msg { return sudoAnswerMsg{u, secret} },
		Cancel: sudoCancelMsg{u},
	}
	if s.Again {
		q.Problem = "Wrong password, try again."
	}
	if s.Status == api.SudoAsksConsent {
		q.Title, q.NoInput = "Use sudo?", true
		q.Lines = append(q.Lines, "sudo needs no password here.")
	}
	a.host.AskSecret(q)
}

func (a *base) answerSudo(msg sudoAnswerMsg) {
	u := msg.u
	if u.on != a.client {
		clear(msg.secret)
		return
	}
	a.client.AnswerSudo(msg.secret, func(s api.SudoState, err error) { a.sudoSays(u, s, err) })
}

func (a *base) cancelSudo(u *unlock) {
	if u.on == a.client {
		a.stopSudo()
		u.fail("")
	}
}

// stopSudo ends sudo, or gives up its question.
func (a *base) stopSudo() {
	a.client.Sudo.Open = false
	a.client.StopSudo(func(error) {})
}

// readSudo learns once how sudo stands, which may be open from before this user interface was started.
func (a *base) readSudo() {
	on := a.client
	if on.Sudo.Asked {
		return
	}
	on.Sudo.Asked = true
	on.ReadSudo(func(s api.SudoState, err error) {
		// An older server knows nothing of sudo, which is as good as closed.
		if err == nil && on == a.client && s.Status == api.SudoOpen && s.Keep != api.SudoOnce {
			a.opened(s)
		}
	})
}

// sudoLine tells that sudo is open, "" if it is not.
func (a *base) sudoLine() string {
	switch {
	case !a.sudoOpen():
		return ""
	case a.client.Sudo.Until.IsZero():
		return "Sudo is open until you disconnect."
	}
	left := a.client.Sudo.Until.Sub(a.now())
	if left <= time.Minute {
		return "Sudo is open for less than a minute."
	}
	return fmt.Sprintf("Sudo is open for %d more minutes.", (left+time.Minute-1)/time.Minute)
}

// sudoButtons offer to end an open sudo.
func (a *base) sudoButtons(out []look.Action) []look.Action {
	if a.sudoOpen() {
		out = append(out, look.Action{Key: keyEndSudo, Label: "End sudo"})
	}
	return out
}
