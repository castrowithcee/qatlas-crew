package server

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func init() { methods[api.MethodEventsWait] = handle((*client).eventsWait) }

var eventKinds = []string{
	state.EvSpaceCreated, state.EvSpaceRenamed, state.EvSpaceMoved, state.EvSpaceClosed, state.EvSpacePinned,
	state.EvSpaceGit, state.EvSpaceMetadata, state.EvTabCreated, state.EvTabRenamed, state.EvTabMoved, state.EvTabClosed, state.EvTabResized,
	state.EvStackCreated, state.EvStackClosed, state.EvStacksChanged,
	state.EvGroupCreated, state.EvGroupRenamed, state.EvGroupRemoved, state.EvTabGrouped, state.EvPaneCreated,
	state.EvPaneClosed, state.EvPaneRenamed, state.EvPaneUpdated, state.EvPaneMoved,
	state.EvPaneCleared, state.EvPaneExited,
	state.EvClientJoined, state.EvClientLeft, state.EvClientView, state.EvClientFocus, state.EvNotice,
	state.EvWindowTitle, state.EvLeftovers,
}

// formerEvents were about the panes a tab was split into.
var formerEvents = []string{"layout.changed", "tab.zoomed"}

var agentStatuses = []string{api.AgentBlocked, api.AgentDone, api.AgentWorking, api.AgentIdle, api.AgentUnknown}

// wakeClients tells the connections and the waits that there may be news. The
// caller holds s.mu.
func (s *Server) wakeClients() {
	for c := range s.clients {
		poke(c.wake)
	}
	for wake := range s.eventWaits {
		poke(wake)
	}
}

func checkEventsWait(p api.EventsWait) error {
	switch {
	case slices.Contains(formerEvents, p.Event):
		return invalid("a tab has one pane, so %s no longer happens, wait for %s", p.Event, state.EvStacksChanged)
	case !slices.Contains(eventKinds, p.Event):
		return invalid("unknown event")
	case p.AgentStatus != "" && (p.Event != state.EvPaneUpdated || p.Pane == ""):
		return invalid("a status of an agent goes with pane.updated and a pane")
	case p.AgentStatus != "" && !slices.Contains(agentStatuses, p.AgentStatus):
		return invalid("unknown status")
	case p.TimeoutMS < 0 || p.TimeoutMS > maxTimeout:
		return invalid("timeout out of range")
	}
	return nil
}

// eventWait is one wait, guarded by Server.mu.
type eventWait struct {
	c    *client
	p    api.EventsWait
	from uint64
	wake chan struct{}
}

// matches returns the answer if e is what is waited for.
func (w *eventWait) matches(e state.Event) (api.EventMatch, bool) {
	p := w.p
	if e.Kind != p.Event || (p.Space != "" && e.Space != p.Space) || (p.Tab != "" && e.Tab != p.Tab) ||
		(p.Pane != "" && e.Pane != p.Pane) || !w.hasStatus() {
		return api.EventMatch{}, false
	}
	return w.answer(e), true
}

func (w *eventWait) hasStatus() bool {
	if w.p.AgentStatus == "" {
		return true
	}
	pn := w.c.s.panes[w.p.Pane]
	return pn != nil && w.c.s.paneFor(w.c, pn).AgentStatus == w.p.AgentStatus
}

func (w *eventWait) answer(e state.Event) api.EventMatch {
	m := w.c.s.eventMessage(w.c, e)
	out := api.EventMatch{Seq: m.Seq, Event: m.Method}
	_ = json.Unmarshal(m.Params, &out.Data) // encoded just now
	return out
}

// begin checks that what is named exists, unless the wait looks back, and
// returns an answer if there is one already.
func (w *eventWait) begin() (*api.EventMatch, error) {
	s := w.c.s
	s.mu.Lock()
	defer s.mu.Unlock()
	w.from = s.session.EventSeq
	if w.p.After != nil {
		w.from = *w.p.After
	} else if err := w.exists(); err != nil {
		return nil, err
	} else if w.p.AgentStatus != "" && w.hasStatus() {
		sp, t, err := s.session.FindPane(w.p.Pane)
		if err != nil {
			return nil, err
		}
		m := w.answer(state.Event{Seq: w.from, Kind: state.EvPaneUpdated, Space: sp.ID, Tab: t.ID, Pane: w.p.Pane})
		return &m, nil
	}
	s.eventWaits[w.wake] = struct{}{}
	poke(w.wake)
	return nil, nil
}

func (w *eventWait) exists() (err error) {
	s := w.c.s.session
	if w.p.Space != "" {
		if _, err = s.FindSpace(w.p.Space); err != nil {
			return err
		}
	}
	if w.p.Tab != "" {
		if _, _, err = s.FindTab(w.p.Tab); err != nil {
			return err
		}
	}
	if w.p.Pane != "" {
		_, _, err = s.FindPane(w.p.Pane)
	}
	return err
}

// look searches the events that are new.
func (w *eventWait) look() (api.EventMatch, bool, error) {
	s := w.c.s
	s.mu.Lock()
	defer s.mu.Unlock()
	events, ok := s.session.EventsSince(w.from)
	if !ok {
		return api.EventMatch{Seq: s.session.EventSeq, Event: api.EventReset}, true, nil
	}
	w.from = s.session.EventSeq
	for _, e := range events {
		if m, ok := w.matches(e); ok {
			return m, true, nil
		}
	}
	// Nothing more comes from what is gone.
	err := w.exists()
	if err != nil && w.p.Pane != "" {
		err = errPaneEnded
	}
	return api.EventMatch{}, false, err
}

func (w *eventWait) run(timeout <-chan time.Time) (any, error) {
	defer func() {
		w.c.s.mu.Lock()
		defer w.c.s.mu.Unlock()
		delete(w.c.s.eventWaits, w.wake)
	}()
	late := false
	for {
		res, done, err := w.look()
		switch {
		case done:
			return res, nil
		case err != nil:
			return nil, err
		case late:
			return nil, errTimeout
		}
		select {
		case <-w.wake:
		case <-timeout:
			late = true // one more look
		case <-w.c.done:
			return nil, errPaneEnded // nobody hears this
		}
	}
}

func (c *client) eventsWait(p api.EventsWait) (any, error) {
	if err := checkEventsWait(p); err != nil {
		return nil, err
	}
	if c.waits.Add(1) > maxWaits {
		c.waits.Add(-1)
		return nil, invalid("too many waits on one connection")
	}
	w := &eventWait{c: c, p: p, wake: make(chan struct{}, 1)}
	now, err := w.begin()
	switch {
	case err != nil:
		c.waits.Add(-1)
		return nil, err
	case now != nil:
		c.waits.Add(-1)
		return now, nil
	}
	var timeout <-chan time.Time
	if p.TimeoutMS > 0 {
		timeout = time.After(time.Duration(p.TimeoutMS) * time.Millisecond)
	}
	return deferred(func() (any, error) {
		defer c.waits.Add(-1)
		return w.run(timeout)
	}), nil
}
