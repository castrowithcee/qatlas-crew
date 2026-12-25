package ui

import (
	"errors"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/client"
)

// renewedShown is longer than for other hints, as it shows while the session opens.
const renewedShown = 5 * time.Second

// ErrHandover ends a client whose session gets another server. Whoever ran it opens the session again, with the
// program that is installed then.
var ErrHandover = errors.New("another server takes over the session")

// handing is about the server here leaving for another one.
type handing struct{ from *client.Client }

// pending reports that c, the client of the server here, is the one whose server leaves: a new connection follows.
func (h handing) pending(c *client.Client) bool { return h.from != nil && h.from == c }

// noteHandover leaves once unsaved work is kept, when the server of c, the one here, is about to go. Text that is
// nowhere but here keeps the user interface open. It then goes on with the next server by itself.
func (m *Model) noteHandover(c *client.Client) {
	if c == nil || !c.Handover() || m.handing.from == c {
		return
	}
	m.handing.from = c
	if m.leaving != nil {
		return // the user leaves anyway
	}
	m.depart(departure{verb: "Reopen", ends: true, quiet: true, run: func(m *Model) {
		if m.prompt == nil || !m.prompt.modified() {
			m.quit(ErrHandover)
		}
	}})
}

// sayRenewed shows once that opening the session has replaced its server.
func (m *Model) sayRenewed() {
	if text := m.side.Renewed; text != "" {
		m.side.Renewed = ""
		m.later = append(m.later, m.showHint(copyHint{text: clean(text, false)}, renewedShown))
	}
}
