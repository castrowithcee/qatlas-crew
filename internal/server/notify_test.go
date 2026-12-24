// Test cases are adapted from herdr (src/app/mod.rs,
// src/server/headless/tests/mod.rs), Copyright herdr contributors, licensed
// under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package server

import (
	"errors"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// notifying starts a server that gives clients the time of a test to answer.
func notifying(t *testing.T) *testServer {
	t.Helper()
	s := startServer(t, newFake())
	s.answerWithin(deadline)
	return s
}

func (s *testServer) answerWithin(wait time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notices.wait = wait
}

// shower attaches a client that can show notifications.
func (s *testServer) shower() *testClient {
	s.t.Helper()
	c := s.connect(proto.CapNotify)
	c.must(api.MethodClientAttach, api.Size{Cols: 80, Rows: 24}, nil)
	return c
}

type shownResult struct {
	res api.NotificationResult
	err error
}

// askNotification asks for a notification aside, as the answer takes until the client has
// given its own.
func askNotification(c *testClient, p api.NotificationShow) <-chan shownResult {
	out := make(chan shownResult, 1)
	go func() {
		var r shownResult
		r.err = c.call(api.MethodNotificationShow, p, &r.res)
		out <- r
	}()
	return out
}

func result(t *testing.T, ch <-chan shownResult) shownResult {
	t.Helper()
	select {
	case r := <-ch:
		return r
	case <-time.After(deadline):
		t.Fatal("no answer to the notification")
		return shownResult{}
	}
}

func wantReason(t *testing.T, ch <-chan shownResult, reason string) {
	t.Helper()
	r := result(t, ch)
	want := api.NotificationResult{Shown: reason == api.NotifyShown, Reason: reason}
	if r.err != nil || r.res != want {
		t.Fatalf("got %+v, %v, want %+v", r.res, r.err, want)
	}
}

// notifications returns what the client was told to show.
func (c *testClient) notifications() (out []api.Notification) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, e := range c.events {
		if e.name == api.EventNotification && e.Notification != nil {
			out = append(out, *e.Notification)
		}
	}
	return out
}

func (c *testClient) notification(n int) api.Notification {
	c.t.Helper()
	testutil.WaitFor(c.t, deadline, "a notification", func() bool { return len(c.notifications()) >= n })
	return c.notifications()[n-1]
}

// forgetShown lets the next notification pass the rate limit.
func (s *testServer) forgetShown(at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notices.shown = at
}

func TestNotificationWithoutClient(t *testing.T) {
	s := startServer(t, newFake())
	command := s.connect()
	wantReason(t, askNotification(command, api.NotificationShow{Title: "build failed"}), api.NotifyNoClient)
	command.wantCode(api.CodeInvalid, api.MethodNotificationShow, api.NotificationShow{Title: "\n\t\x1b[31m"})
	command.wantCode(api.CodeInvalid, api.MethodNotificationShow,
		api.NotificationShow{Title: "a", Position: "middle"})
	command.wantCode(api.CodeInvalid, api.MethodNotificationShow, api.NotificationShow{Title: "a", Sound: "loud"})

	old, _ := s.attach(80, 24) // without the capability
	wantReason(t, askNotification(command, api.NotificationShow{Title: "build failed"}), api.NotifyNoClient)
	if n := old.notifications(); n != nil {
		t.Errorf("an old client was told %+v", n)
	}
}

func TestNotificationToOneClient(t *testing.T) {
	s := notifying(t)
	c, command := s.shower(), s.connect()
	long := make([]rune, 300)
	for i := range long {
		long[i] = 'x'
	}
	done := askNotification(command, api.NotificationShow{Title: "api: \x1b]0;t\x07build\u202e\n\x07failed",
		Body: string(long), Position: api.NotifyTopLeft, Sound: api.SoundRequest})
	n := c.notification(1)
	if n.Title != "api: build failed" || len(n.Body) != api.MaxNotifyBody || n.Position != "top-left" ||
		n.Sound != "request" {
		t.Fatalf("sent %+v", n)
	}
	// Another one while this one waits is too many.
	wantReason(t, askNotification(command, api.NotificationShow{Title: "second"}), api.NotifyRateLimited)
	// Only who was asked may answer.
	other := s.connect()
	other.wantCode(api.CodeNotFound, api.MethodNotificationAnswer,
		api.NotificationAnswer{ID: n.ID, Reason: api.NotifyShown})
	c.wantCode(api.CodeNotFound, api.MethodNotificationAnswer,
		api.NotificationAnswer{ID: n.ID + 1, Reason: api.NotifyShown})
	c.wantCode(api.CodeInvalid, api.MethodNotificationAnswer, api.NotificationAnswer{ID: n.ID, Reason: "?"})
	c.must(api.MethodNotificationAnswer, api.NotificationAnswer{ID: n.ID, Reason: api.NotifyShown}, nil)
	wantReason(t, done, api.NotifyShown)

	s.forgetShown(time.Now().Add(time.Hour)) // one was just shown
	wantReason(t, askNotification(command, api.NotificationShow{Title: "third"}), api.NotifyRateLimited)

	// What the client says goes on, and nothing shown limits nothing.
	s.forgetShown(time.Time{})
	for i, reason := range []string{api.NotifyDisabled, api.NotifyBusy, api.NotifyNoClient} {
		done = askNotification(command, api.NotificationShow{Title: "again"})
		n = c.notification(i + 2)
		c.must(api.MethodNotificationAnswer, api.NotificationAnswer{ID: n.ID, Reason: reason}, nil)
		wantReason(t, done, reason)
	}
}

func TestNotificationToTheClientInFront(t *testing.T) {
	s := notifying(t)
	first := s.shower()
	made := first.space(api.Launch{})
	second := s.shower()
	command := s.connect()
	answered := func(to *testClient, n int) {
		done := askNotification(command, api.NotificationShow{Title: "hello"})
		got := to.notification(n)
		to.must(api.MethodNotificationAnswer, api.NotificationAnswer{ID: got.ID, Reason: api.NotifyShown}, nil)
		wantReason(t, done, api.NotifyShown)
		s.forgetShown(time.Time{})
	}
	answered(second, 1) // attached last
	if n := first.notifications(); n != nil {
		t.Errorf("the client behind was told %+v", n)
	}
	first.typeText(made.Pane, "x")
	answered(first, 1)
	if n := second.notifications(); len(n) != 1 {
		t.Errorf("the client behind was told %+v", n)
	}
}

func TestNotificationWithoutAnswer(t *testing.T) {
	s := notifying(t)
	c, command := s.shower(), s.connect()
	done := askNotification(command, api.NotificationShow{Title: "gone"})
	c.notification(1)
	if err := c.conn.Close(); err != nil {
		t.Fatal(err)
	}
	wantReason(t, done, api.NotifyNoClient)

	testutil.WaitFor(t, deadline, "the client to leave", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.foreground() == nil
	})
	s.answerWithin(time.Millisecond)
	s.shower()
	var e *proto.Error
	r := result(t, askNotification(command, api.NotificationShow{Title: "silent"}))
	if !errors.As(r.err, &e) || e.Code != api.CodeTimeout {
		t.Fatalf("got %+v, %v", r.res, r.err)
	}
}
