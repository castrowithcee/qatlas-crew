// The cases about delays and about waking up are adapted from herdr
// (src/client/endpoint/supervisor.rs, registry.rs), Copyright herdr contributors,
// licensed under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package machines

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/session"
)

func typeIn(m Machine, text string) {
	m.Client.Send(api.MethodPanePaste, api.PanePaste{Pane: m.Client.Focused(), Text: text})
}

// typed returns what reached the newest server of a machine since the last call.
func typed(h *host) (out []string) {
	for _, one := range h.now().Requests() {
		if one.Method == api.MethodPanePaste {
			out = append(out, one.Params)
		}
	}
	return out
}

func TestAHangingMachineDelaysNobody(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, "one", "hangs", "never answers")
		r.hosts["never answers"].hangs = true
		r.begin()
		r.choose("one")
		one := r.Selected()
		r.hosts["hangs"].now().Hang()
		start := time.Now()
		for time.Since(start) < time.Minute {
			at := time.Now()
			typeIn(one, "x")
			r.settle()
			r.hosts["one"].now().Show(one.Client.Focused(), clienttest.Screen(1, 1, "x"))
			r.settle()
			if got := typed(r.hosts["one"]); len(got) != 1 || one.Client.Screen(one.Client.Focused()) == nil || time.Since(at) != 0 {
				t.Fatalf("got %v after %v", got, time.Since(at))
			}
			one.Client.SendLatest("x", api.MethodPaneFocus, api.Target{ID: one.Client.Focused()})
			r.pass(700 * time.Millisecond)
		}
		if r.want("one", Connected).Client != one.Client {
			t.Error("the selected machine was connected anew")
		}
	})
}

func TestOutageAndReturn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, "one", "two").begin()
		r.choose("one")
		h, before, other := r.hosts["one"], r.Selected(), r.want("two", Connected)
		pane := before.Client.Focused()
		h.now().Show(pane, clienttest.Screen(4, 1, "last"))
		r.settle()
		h.now().Hang()
		h.set(func(h *host) {
			h.refuse = &remote.Error{Target: "one", Kind: remote.ErrUnreachable, Detail: "\x1b[2Jgone"}
		})
		typeIn(before, "sent into the void")
		r.pass(heartbeatTimeout - time.Second)
		r.want("one", Connected)
		r.pass(time.Second + heartbeatInterval + 2*time.Second) // ssh takes a while to end
		m := r.want("one", Unreachable)
		if r.Selected().ID != before.ID || m.Client != before.Client || m.Client.Screen(pane) == nil {
			t.Error("the last screen is gone")
		}
		r.pass(time.Minute)
		if m = r.want("one", Unreachable); strings.Contains(m.Reason, "\x1b") || !strings.Contains(m.Reason, "gone") {
			t.Errorf("because of %q", m.Reason)
		}
		typeIn(m, "typed meanwhile")

		h.set(func(h *host) { h.refuse = nil })
		r.pass(maxDelay)
		m = r.want("one", Connected)
		r.front("one")
		typeIn(m, "after")
		r.settle()
		if got := typed(h); len(got) != 1 || !strings.Contains(got[0], "after") {
			t.Errorf("the new server got %v", got)
		}
		if r.want("two", Connected).Client != other.Client {
			t.Error("the outage reached another machine")
		}
	})
}

func TestAttemptsGetRarer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, "one")
		h := r.hosts["one"]
		h.refuse = remote.ErrUnreachable
		r.begin()
		r.pass(20 * time.Minute)
		var gaps []time.Duration
		for i := 1; i < len(h.tries); i++ {
			gaps = append(gaps, h.tries[i].Sub(h.tries[i-1]))
		}
		want := []time.Duration{500 * time.Millisecond, time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second,
			16 * time.Second, 32 * time.Second, 64 * time.Second, 120 * time.Second, 120 * time.Second}
		if len(gaps) < len(want) || !slices.Equal(gaps[:len(want)], want) {
			t.Errorf("gaps %v, want %v", gaps, want)
		}

		h.attempts()
		if err := r.Reconnect(r.at("one").ID); err != nil {
			t.Fatal(err)
		}
		r.want("one", Connecting)
		r.settle()
		r.pass(firstDelay)
		if n := h.attempts(); n != 2 {
			t.Errorf("%d attempts after one was asked for, want it and the next", n)
		}
		h.set(func(h *host) { h.refuse = nil })
		r.pass(time.Minute)
		client := r.want("one", Connected).Client
		if err := r.Reconnect(r.at("one").ID); err != nil || r.want("one", Connected).Client != client {
			t.Error("a machine that is connected was connected anew")
		}
	})
}

func TestShortConnectionsKeepTheDelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, "one").begin()
		h := r.hosts["one"]
		const after = 40 * time.Second // from one loss to the next, too short to count as a success
		lose := func() time.Duration {
			r.want("one", Connected)
			h.attempts()
			start := time.Now()
			h.now().Close()
			r.settle()
			r.want("one", Unreachable)
			r.pass(after)
			h.mu.Lock()
			defer h.mu.Unlock()
			return h.tries[0].Sub(start)
		}
		for i := range 5 {
			if got, want := lose(), firstDelay<<i; got != want {
				t.Errorf("loss %d: tried again after %v, want %v", i, got, want)
			}
		}
		r.pass(stablePeriod)
		if got := lose(); got != firstDelay {
			t.Errorf("after a lasting connection %v", got)
		}
	})
}

func TestWhatOnlyAPersonCanMendRests(t *testing.T) {
	for err, want := range map[error]State{
		&remote.Error{Target: "one", Kind: remote.ErrAuthRequired}:   LoginNeeded,
		&remote.Error{Target: "one", Kind: remote.ErrHostKeyUnknown}: LoginNeeded,
		&remote.Error{Target: "one", Kind: remote.ErrHostKeyChanged}: LoginNeeded,
		&remote.Error{Target: "one", Kind: remote.ErrNotInstalled}:   Outdated,
		&remote.Error{Target: "one", Kind: remote.ErrOtherVersion}:   Outdated,
	} {
		synctest.Test(t, func(t *testing.T) {
			r := newRig(t, "one")
			h := r.hosts["one"]
			h.refuse = err
			r.begin()
			r.pass(time.Hour)
			r.post(r.woke)
			r.pass(time.Hour)
			if m := r.want("one", want); m.Reason != err.Error() || !errors.Is(m.Err, err) {
				t.Errorf("because of %q", m.Reason)
			}
			if n := h.attempts(); n != 1 {
				t.Errorf("%v: %d attempts", err, n)
			}
			for _, ask := range []func(string) error{r.Reconnect, r.Select} {
				if err := ask(r.at("one").ID); err != nil {
					t.Fatal(err)
				}
				r.pass(time.Hour)
				r.want("one", want)
				if n := h.attempts(); n != 1 {
					t.Errorf("%v: %d attempts after one was asked for", err, n)
				}
			}
			h.set(func(h *host) { h.refuse = nil })
			if err := r.Reconnect(r.at("one").ID); err != nil {
				t.Fatal(err)
			}
			r.settle()
			r.want("one", Connected)
			r.front("one")
		})
	}
	if stateAfter(session.ErrOtherVersion) != Outdated || stateAfter(errors.New("else")) != Unreachable {
		t.Error("the state of other errors is wrong")
	}
}

func TestAfterSleep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, "waits", "tries", "works")
		r.hosts["waits"].refuse = remote.ErrUnreachable
		r.begin()
		r.hosts["tries"].set(func(h *host) { h.hangs = true })
		r.hosts["tries"].now().Hang()
		r.pass(10 * time.Minute)
		waits, tries, works := r.hosts["waits"], r.hosts["tries"], r.want("works", Connected).Client
		waits.attempts()
		tries.attempts()

		r.post(r.woke)
		r.settle()
		if a, b := waits.attempts(), tries.attempts(); a != 1 || b != 1 {
			t.Errorf("attempts right after waking up: %d and %d, want 1 and 1", a, b)
		}
		if r.want("works", Connected).Client != works {
			t.Error("a connection that survived was replaced")
		}
		// The network needs a while to come back.
		r.pass(20 * time.Second)
		if n := waits.attempts(); n != 10 {
			t.Errorf("%d attempts in 20 s, want one every 2 s", n)
		}
		waits.set(func(h *host) { h.refuse = nil })
		r.pass(recoveryDelay)
		r.want("waits", Connected)
	})
}

func TestAStoppedServerStaysStopped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, "one").begin()
		for _, target := range []string{"", "one"} {
			h := r.hosts[target]
			h.set(func(h *host) { h.refuse, h.starts = remote.ErrNotRunning, nil })
			h.now().Close()
			r.pass(time.Minute)
			r.want(target, Unreachable)
			if len(h.starts) == 0 || slices.Contains(h.starts, true) {
				t.Errorf("%q: started %v", target, h.starts)
			}
			h.set(func(h *host) { h.refuse, h.starts = nil, nil })
			if err := r.Reconnect(r.at(target).ID); err != nil {
				t.Fatal(err)
			}
			r.settle()
			r.want(target, Connected)
			if !slices.Equal(h.starts, []bool{true}) {
				t.Errorf("%q: asked for it started %v", target, h.starts)
			}
		}
		r.front("")
	})
}

func TestALostMachineIsStartedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, "one").begin()
		h := r.hosts["one"]
		h.set(func(h *host) { h.starts = nil })
		h.now().Hang() // it may have been restarted
		r.pass(time.Minute)
		r.want("one", Connected)
		if !slices.Equal(h.starts, []bool{true}) {
			t.Errorf("started %v", h.starts)
		}
	})
}
