package ui

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/session"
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
		if !m.changedPrompts() {
			m.quit(ErrHandover)
		}
	}})
}

// RenewalText is what to say about an older server on machine, "" for this one: that it was replaced, or why not.
func RenewalText(machine string, r session.Renewal) (renewed, notRenewed string) {
	what, server := "", "The server"
	if machine != "" {
		what, server = " the server on "+machine, "The server on "+machine
	}
	if r.Kept == "" {
		return "Updated" + what + " to " + r.Version + ". All programs keep running.", ""
	}
	return "", server + " is still of version " + r.Version + ": " + r.Kept
}

// Renewals takes what became of older servers on other machines from the goroutines that connect to them. The user
// interface looks at it after every connection.
type Renewals struct {
	mu   sync.Mutex
	news []machineRenewal
}

type machineRenewal struct {
	machine string
	session.Renewal
	note string // why qcrew there was not updated, instead of the rest
}

// Add may be called from any goroutine.
func (r *Renewals) Add(machine string, what session.Renewal) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.news = append(r.news, machineRenewal{machine: machine, Renewal: what})
}

// Tell is Add for a note that stays until the user closes it, see NotUpdated and ForeignInstall. The caller
// gives it only once.
func (r *Renewals) Tell(note string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.news = append(r.news, machineRenewal{note: note})
}

func (r *Renewals) take() []machineRenewal {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	news := r.news
	r.news = nil
	return news
}

// takeRenewals puts the news from other machines with what opening the session here has to say. A connection that comes
// again and again with the same reason does not repeat it.
func (m *Model) takeRenewals() {
	for _, one := range m.side.Renewals.take() {
		if one.note != "" {
			m.side.NotRenewed = strings.TrimPrefix(m.side.NotRenewed+"\n"+clean(one.note, false), "\n")
			continue
		}
		before := m.machine.kept[one.machine]
		renewed, kept := RenewalText(one.machine, one.Renewal)
		if kept = clean(kept, false); kept != "" && kept == before {
			continue
		}
		lines := slices.DeleteFunc(strings.Split(m.side.NotRenewed, "\n"), func(line string) bool { return line == "" || line == before })
		if kept != "" {
			lines = append(lines, kept)
		} else {
			m.side.Renewed = renewed
		}
		if m.side.NotRenewed = strings.Join(lines, "\n"); m.machine.kept == nil {
			m.machine.kept = map[string]string{}
		}
		m.machine.kept[one.machine] = kept
	}
}

// sayRenewed shows once that a server was replaced to open its session.
func (m *Model) sayRenewed() {
	m.takeRenewals()
	if text := m.side.Renewed; text != "" {
		m.side.Renewed = ""
		m.later = append(m.later, m.showHint(copyHint{text: clean(text, false)}, renewedShown))
	}
}
