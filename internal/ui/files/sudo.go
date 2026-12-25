package files

import (
	"errors"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// keyEndSudo ends sudo at once, wherever the area is.
const keyEndSudo = "ctrl+l"

// sudoState is what the area knows about sudo on its connection.
type sudoState struct {
	open  bool // for further requests, never for a grant that is used up
	until time.Time
	epoch int  // counts connections, what belongs to an older one is dropped
	read  bool // the server was asked how sudo stands
}

// unlock is one thing that waits for sudo.
type unlock struct {
	file, verb string
	epoch      int
	wanted     func() bool // it is still on the screen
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
func (a *Area) sudoOpen() bool {
	if a.sudo.open && !a.sudo.until.IsZero() && !a.now().Before(a.sudo.until) {
		a.sudo.open = false
	}
	return a.sudo.open
}

func (a *Area) keep() string {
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
func (a *Area) withSudo(u *unlock) {
	u.epoch = a.sudo.epoch
	if a.sudoOpen() {
		u.run(false)
		return
	}
	a.client.StartSudo(a.keep(), func(s api.SudoState, err error) { a.sudoSays(u, s, err) })
}

// sudoSays takes what sudo does next.
func (a *Area) sudoSays(u *unlock, s api.SudoState, err error) {
	if u.epoch != a.sudo.epoch {
		return
	}
	switch {
	case err != nil:
		u.fail(sudoFailure(err))
	case s.Status == api.SudoOpen:
		a.opened(s)
		u.run(true)
		if s.Keep == api.SudoOnce {
			a.sudo.open = false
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
func (a *Area) opened(s api.SudoState) {
	a.sudo.open, a.sudo.until = true, time.Time{}
	if s.LeftMS > 0 {
		a.sudo.until = a.now().Add(time.Duration(s.LeftMS) * time.Millisecond)
	}
}

func sudoFailure(err error) string {
	switch codeOf(err) {
	case api.CodeSudoWrong:
		return "sudo did not take the password"
	case api.CodeUnknownMethod:
		return "the server on that machine is too old for sudo, update it"
	}
	return reason(err)
}

var keepWords = map[string]string{
	api.SudoOnce: "for this file only", api.SudoFiveMinutes: "for 5 minutes",
	api.SudoFifteenMinutes: "for 15 minutes", api.SudoConnection: "until you disconnect",
}

func (a *Area) askSudo(u *unlock, s api.SudoState) {
	q := ui.SecretQuestion{
		Title: "Password for sudo", Accept: u.verb,
		Lines:  []string{"File: " + u.file, "Sudo stays open " + keepWords[s.Keep] + "."},
		Answer: func(secret []byte) tea.Msg { return sudoAnswerMsg{u, secret} },
		Cancel: sudoCancelMsg{u},
	}
	if s.Again {
		q.Lines = append([]string{"Wrong password, try again."}, q.Lines...)
	}
	if s.Status == api.SudoAsksConsent {
		q.Title, q.NoInput = "Use sudo?", true
		q.Lines = append(q.Lines, "sudo needs no password here.")
	}
	a.host.AskSecret(q)
}

func (a *Area) answerSudo(msg sudoAnswerMsg) {
	u := msg.u
	if u.epoch != a.sudo.epoch {
		clear(msg.secret)
		return
	}
	a.client.AnswerSudo(msg.secret, func(s api.SudoState, err error) { a.sudoSays(u, s, err) })
}

func (a *Area) cancelSudo(u *unlock) {
	if u.epoch == a.sudo.epoch {
		a.stopSudo()
		u.fail("")
	}
}

// stopSudo ends sudo, or gives up its question.
func (a *Area) stopSudo() {
	a.sudo.open = false
	a.client.StopSudo(func(error) {})
}

// readSudo learns once how sudo stands, which may be open from before the area was made.
func (a *Area) readSudo() {
	if a.sudo.read {
		return
	}
	a.sudo.read = true
	epoch := a.sudo.epoch
	a.client.ReadSudo(func(s api.SudoState, err error) {
		// An older server knows nothing of sudo, which is as good as closed.
		if err == nil && epoch == a.sudo.epoch && s.Status == api.SudoOpen && s.Keep != api.SudoOnce {
			a.opened(s)
		}
	})
}

// sudoLine tells that sudo is open, "" if it is not.
func (a *Area) sudoLine() string {
	switch {
	case !a.sudoOpen():
		return ""
	case a.sudo.until.IsZero():
		return "Sudo is open until you disconnect."
	}
	left := a.sudo.until.Sub(a.now())
	if left <= time.Minute {
		return "Sudo is open for less than a minute."
	}
	return fmt.Sprintf("Sudo is open for %d more minutes.", (left+time.Minute-1)/time.Minute)
}

// sudoButtons offer to end an open sudo.
func (a *Area) sudoButtons(out []look.Action) []look.Action {
	if a.sudoOpen() {
		out = append(out, look.Action{Key: keyEndSudo, Label: "End sudo"})
	}
	return out
}

// openWithSudo reads the file of d, which the rights of the server are not enough for.
func (a *Area) openWithSudo(p *place, d *document) {
	a.withSudo(&unlock{
		file: d.root + "/" + d.path, verb: "Open",
		wanted: func() bool { return a.shown && a.at == p && p.file == d },
		run:    func(fresh bool) { a.readWithSudo(p, d, fresh) },
		fail: func(why string) {
			d.edit = false
			if why != "" {
				d.message = "Could not read the file: " + why + "."
			}
		},
	})
}

func (a *Area) readWithSudo(p *place, d *document, fresh bool) {
	req := api.FilesRead{FilesAt: api.FilesAt{Space: p.space, Root: d.root, Path: d.path}, Sudo: true}
	direct(a, api.MethodFilesRead, req, func(res api.FileContent, err error) {
		switch {
		case p.file != d:
		case !fresh && codeOf(err) == api.CodeSudoClosed:
			a.sudo.open = false
			a.openWithSudo(p, d)
		default:
			a.took(d, res, err)
		}
	})
}

// saveWithSudo writes what the rights of the server are not enough for. The text stays if it is given up.
func (a *Area) saveWithSudo(b *buffer, revision string) {
	b.say("Not saved: your rights are not enough for this file.", true)
	a.withSudo(a.bufferUnlock(b, "Save", func(fresh bool) { a.send(b, revision, true, fresh) }))
}

func (a *Area) bufferUnlock(b *buffer, verb string, run func(fresh bool)) *unlock {
	return &unlock{
		file: b.root + "/" + b.path, verb: verb, run: run,
		wanted: func() bool { return a.shown && a.at != nil && a.at.edit == b && !b.closed },
		fail: func(why string) {
			b.closeAfter = false
			if why != "" {
				b.say("Not saved: "+why+".", true)
			}
		},
	}
}
