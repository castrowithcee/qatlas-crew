package server

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func anyEvent(api.Event) bool { return true }

func TestSubscribe(t *testing.T) {
	starter := newFake()
	s := startServer(t, starter)
	c := s.connect()
	var first api.Created
	c.must(api.MethodSpaceCreate, api.SpaceCreate{}, &first)
	term := starter.next(t)

	live := s.connect()
	var sub api.Subscribed
	live.must(api.MethodEventsSubscribe, api.EventsSubscribe{}, &sub)
	old := s.connect()
	zero := uint64(0)
	old.must(api.MethodEventsSubscribe, api.EventsSubscribe{After: &zero}, nil)
	old.waitEvent(state.EvSpaceCreated, anyEvent)

	var made api.Created
	c.must(api.MethodTabCreate, api.TabCreate{Space: first.Space}, &made)
	live.waitEvent(state.EvTabCreated, func(e api.Event) bool { return e.Tab == made.Tab })
	term.say(t, "output")
	live.mu.Lock()
	for _, e := range live.events {
		if e.seq <= sub.Seq {
			t.Errorf("event %d %s from before %d", e.seq, e.name, sub.Seq)
		}
	}
	if len(live.frames) > 0 {
		t.Error("a subscriber got screens")
	}
	live.mu.Unlock()
	live.wantCode(api.CodeInvalid, api.MethodEventsSubscribe, api.EventsSubscribe{})
	live.wantCode(api.CodeInvalid, api.MethodClientAttach, api.Size{Cols: 80, Rows: 24})
	viewer, _ := s.attach(80, 24)
	viewer.wantCode(api.CodeInvalid, api.MethodEventsSubscribe, api.EventsSubscribe{})
}

func TestSubscribeSaysThatEventsAreLost(t *testing.T) {
	s := startServer(t, newFake())
	s.mu.Lock()
	s.session.NewSpace("a", "")
	for range 5000 {
		_ = s.session.NotePane(s.session.Spaces[0].Tabs[0].PaneIDs()[0], state.EvPaneUpdated, 0)
	}
	s.sync(launch{})
	s.mu.Unlock()
	ahead := uint64(1 << 40)
	zero := uint64(0)
	for _, after := range []*uint64{&zero, &ahead} {
		c := s.connect()
		c.must(api.MethodEventsSubscribe, api.EventsSubscribe{After: after}, nil)
		testutil.WaitFor(t, deadline, "the reset", func() bool {
			c.mu.Lock()
			defer c.mu.Unlock()
			return len(c.events) > 0 && c.events[0].name == api.EventReset
		})
	}
}
