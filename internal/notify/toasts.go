package notify

import "time"

const (
	blockedShown  = 8 * time.Second
	finishedShown = 5 * time.Second
	noteShown     = 10 * time.Second
	maxToasts     = 8
)

// Toast is a message for the display in qcrew. Pane is empty, and Kind 0, for a
// note about qcrew itself.
type Toast struct {
	Pane        string
	Kind        Kind
	Title, Body string
	// Position is a corner such as "top-left", empty for the usual one.
	Position string
	// Level says how the toast is meant where Kind does not.
	Level Level
	// Stays says that a later toast of the same pane neither replaces nor drops this one.
	Stays bool
	// Leftovers says that a click shows the leftover processes of Machine, "" for this one.
	Leftovers bool
	Machine   string
}

// Level is how a toast without a Kind is meant.
type Level int

// The levels: a note, a warning or something that failed.
const (
	Note Level = iota
	Warning
	Failure
)

func (t Toast) shown() time.Duration {
	switch t.Kind {
	case Blocked:
		return blockedShown
	case Finished:
		return finishedShown
	}
	return noteShown
}

// Toasts shows one toast after the other.
type Toasts struct {
	list  []Toast // the first one shows
	until time.Time
}

// Add puts t in the queue in place of an older one of its pane.
func (s *Toasts) Add(now time.Time, t Toast) {
	if t.Pane != "" && !t.Stays {
		s.Drop(now, t.Pane)
	}
	if len(s.list) > maxToasts {
		s.list = append(s.list[:1], s.list[2:]...)
	}
	s.list = append(s.list, t)
	if len(s.list) == 1 {
		s.until = now.Add(t.shown())
	}
}

// Drop takes out the toast of a pane.
func (s *Toasts) Drop(now time.Time, pane string) {
	for i := 0; i < len(s.list); i++ {
		if s.list[i].Pane != pane || s.list[i].Stays {
			continue
		}
		s.list = append(s.list[:i], s.list[i+1:]...)
		if i == 0 && len(s.list) > 0 {
			s.until = now.Add(s.list[0].shown())
		}
		i--
	}
}

// Close removes the toast that shows.
func (s *Toasts) Close(now time.Time) {
	if len(s.list) == 0 {
		return
	}
	if s.list = s.list[1:]; len(s.list) > 0 {
		s.until = now.Add(s.list[0].shown())
	}
}

// Expire closes the toast that shows if its time is over.
func (s *Toasts) Expire(now time.Time) {
	if len(s.list) > 0 && !now.Before(s.until) {
		s.Close(now)
	}
}

// Shown returns the toast that shows.
func (s *Toasts) Shown() (Toast, bool) {
	if len(s.list) == 0 {
		return Toast{}, false
	}
	return s.list[0], true
}

// Next is when the shown toast ends, zero without one.
func (s *Toasts) Next() time.Time {
	if len(s.list) == 0 {
		return time.Time{}
	}
	return s.until
}
