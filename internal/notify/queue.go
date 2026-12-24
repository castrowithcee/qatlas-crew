// The rules for when an agent that waits or has finished is worth telling
// (queue.go, toasts.go), the escape sequences for terminals (terminal.go) and
// the ways to the tools of the system (system.go, sound.go) follow herdr
// (src/app/actions.rs, src/client/shell/notification_policy.rs,
// src/terminal_notify.rs, src/sound.rs, src/platform), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

// Package notify tells the user of a client about agents that wait or have
// finished. It knows no user interface and runs on the machine of the client.
package notify

import (
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// Delay is how long a change must last before it is told.
const Delay = time.Second

// Kind is what there is to tell.
type Kind int

// The kinds.
const (
	Blocked  Kind = iota + 1 // the agent needs an answer
	Finished                 // the agent came to rest after work
)

// State is the part of a title that says what happened.
func (k Kind) State() string {
	if k == Blocked {
		return "needs attention"
	}
	return "finished"
}

// Change is a change of one pane that lasted.
type Change struct {
	Pane string
	Kind Kind
}

// Queue turns the status of the agents over time into changes. Each pane has a
// status that lasted and, while it differs, the time at which the current one
// does too.
type Queue struct {
	panes   map[string]*tracked
	started bool
}

type tracked struct {
	stable, current string
	due             time.Time // zero while current equals stable
}

// Observe takes the status of every pane, empty without an agent. What the
// first call finds is how things are, not news.
func (q *Queue) Observe(now time.Time, status map[string]string) {
	if q.panes == nil {
		q.panes = map[string]*tracked{}
	}
	for id, s := range status {
		p := q.panes[id]
		if p == nil {
			p = &tracked{}
			if !q.started {
				p.stable, p.current = s, s
			}
			q.panes[id] = p
		}
		if p.current == s {
			continue
		}
		p.current, p.due = s, time.Time{}
		if s != p.stable {
			p.due = now.Add(Delay)
		}
	}
	for id := range q.panes {
		if _, ok := status[id]; !ok {
			delete(q.panes, id)
		}
	}
	q.started = true
}

// Due returns the changes that have lasted by now.
func (q *Queue) Due(now time.Time) []Change {
	var out []Change
	for id, p := range q.panes {
		if p.due.IsZero() || now.Before(p.due) {
			continue
		}
		if k := kind(p.stable, p.current); k != 0 {
			out = append(out, Change{id, k})
		}
		p.stable, p.due = p.current, time.Time{}
	}
	slices.SortFunc(out, func(a, b Change) int { return strings.Compare(a.Pane, b.Pane) })
	return out
}

// Next is when Due has something to do, zero if nothing waits.
func (q *Queue) Next() (next time.Time) {
	for _, p := range q.panes {
		next = earlier(next, p.due)
	}
	return next
}

func earlier(a, b time.Time) time.Time {
	if a.IsZero() || !b.IsZero() && b.Before(a) {
		return b
	}
	return a
}

func kind(from, to string) Kind {
	switch {
	case to == api.AgentBlocked:
		return Blocked
	// An agent that rests without being done has finished no work, or the client
	// has seen the end.
	case to == api.AgentDone && (from == api.AgentWorking || from == api.AgentBlocked):
		return Finished
	}
	return 0
}

// Effects says which ways a change takes.
type Effects struct{ Toast, External, Sound bool }

// Decide says which ways to tell about a pane. visible means that it is in the
// tab on the screen, unfocused that the terminal is known not to have the focus.
// Nothing is told about a tab the user looks at. The display in qcrew never
// tells about the tab on the screen.
func Decide(visible, unfocused bool) Effects {
	away := !visible || unfocused
	return Effects{Toast: !visible, External: away, Sound: away}
}
