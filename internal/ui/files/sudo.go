package files

import (
	"errors"
	"fmt"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// doEndSudo is the ID of the button that ends sudo at once.
const doEndSudo = "endsudo"

// sudoOpen reports that requests can use sudo without a question.
func (a *base) sudoOpen() bool { return a.client.Sudo.Usable() }

// codeOf is the error code of the server, "" without one.
func codeOf(err error) string {
	var e *proto.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func (a *base) stopSudo() { a.client.StopSudo(func(error) {}) }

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
			on.Sudo.Take(s)
		}
	})
}

// sudoLine tells that sudo is open, "" if it is not.
func (a *base) sudoLine() string {
	left := a.client.Sudo.Left()
	switch {
	case !a.sudoOpen():
		return ""
	case left == 0:
		return "Sudo is open until you disconnect."
	case left <= time.Minute:
		return "Sudo is open for less than a minute."
	}
	return fmt.Sprintf("Sudo is open for %d more minutes.", (left+time.Minute-1)/time.Minute)
}

// sudoButtons offer to end an open sudo.
func (a *base) sudoButtons(out []look.Action) []look.Action {
	if a.sudoOpen() {
		out = append(out, look.Action{ID: doEndSudo, Label: "End sudo"})
	}
	return out
}
