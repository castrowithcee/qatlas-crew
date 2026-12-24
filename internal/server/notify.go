// Notifications of programs follow herdr (src/server/headless/notifications.rs,
// src/app/api.rs), Copyright herdr contributors, licensed under the Apache
// License 2.0. See THIRD_PARTY_NOTICES.md.

package server

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/notify"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	// notifyGap is the least time between two shown notifications of programs.
	notifyGap = time.Second
	// notifyWait is how long a client may take to answer.
	notifyWait = 5 * time.Second
)

func init() {
	methods[api.MethodNotificationShow] = handle((*client).notificationShow)
	methods[api.MethodNotificationAnswer] = handle((*client).notificationAnswer)
}

// notices is what the server keeps about notifications of programs, guarded by
// Server.mu.
type notices struct {
	last  uint64        // id of the newest
	shown time.Time     // when the last one was shown
	wait  time.Duration // instead of notifyWait, for tests
}

// asked is a notification that a client has not answered yet.
type asked struct {
	id     uint64
	unsent *api.Notification // nil once fetched
	answer chan string       // capacity 1
}

// notification returns the event of a notification not yet sent, nil without
// one. The caller holds Server.mu.
func (c *client) notification() *proto.Message {
	if c.asked == nil || c.asked.unsent == nil {
		return nil
	}
	e := api.Event{Notification: c.asked.unsent}
	c.asked.unsent = nil
	return &proto.Message{Kind: proto.KindEvent, Seq: max(c.seq, 1), Method: api.EventNotification, Params: encode(e)}
}

// notificationText removes escape sequences, control and direction characters from a
// text of a program, joins its blanks and cuts it to most characters.
func notificationText(s string, most int) string {
	return notify.Clean(strings.Join(strings.Fields(ansi.Strip(s)), " "), most)
}

func checkNotification(p *api.NotificationShow) error {
	p.Title, p.Body = notificationText(p.Title, api.MaxNotifyTitle), notificationText(p.Body, api.MaxNotifyBody)
	switch {
	case p.Title == "":
		return invalid("notification title is empty")
	case !slices.Contains([]string{"", api.NotifyTopLeft, api.NotifyTopRight, api.NotifyBottomLeft,
		api.NotifyBottomRight}, p.Position):
		return invalid("position")
	case !slices.Contains([]string{"", api.SoundNone, api.SoundDone, api.SoundRequest}, p.Sound):
		return invalid("sound")
	}
	return nil
}

func notified(reason string) api.NotificationResult {
	return api.NotificationResult{Shown: reason == api.NotifyShown, Reason: reason}
}

func (c *client) notificationShow(p api.NotificationShow) (any, error) {
	if err := checkNotification(&p); err != nil {
		return nil, err
	}
	s := c.s
	s.mu.Lock()
	defer s.mu.Unlock()
	to := s.foreground()
	switch {
	case to == nil || !to.conn.Agreed().Has(proto.CapNotify):
		return notified(api.NotifyNoClient), nil
	case to.asked != nil || time.Since(s.notices.shown) < notifyGap:
		return notified(api.NotifyRateLimited), nil
	}
	s.notices.last++
	a := &asked{id: s.notices.last, answer: make(chan string, 1),
		unsent: &api.Notification{ID: s.notices.last, NotificationShow: p}}
	to.asked = a
	poke(to.wake)
	wait := s.notices.wait
	if wait == 0 {
		wait = notifyWait
	}
	return deferred(func() (any, error) { return c.awaitAnswer(to, a, wait) }), nil
}

// awaitAnswer waits for what the client to says about a, until it or the
// caller is gone or the time is up.
func (c *client) awaitAnswer(to *client, a *asked, wait time.Duration) (any, error) {
	defer func() {
		c.s.mu.Lock()
		defer c.s.mu.Unlock()
		if to.asked == a {
			to.asked = nil
		}
	}()
	limit := time.NewTimer(wait)
	defer limit.Stop()
	select {
	case reason := <-a.answer:
		return notified(reason), nil
	case <-to.done:
		return notified(api.NotifyNoClient), nil
	case <-c.done:
		return nil, errStopping // nobody hears this
	case <-limit.C:
		return nil, fmt.Errorf("%w: the client did not answer, it may or may not show the notification", errTimeout)
	}
}

func (c *client) notificationAnswer(p api.NotificationAnswer) (any, error) {
	switch p.Reason {
	case api.NotifyShown, api.NotifyDisabled, api.NotifyBusy, api.NotifyNoClient:
	default:
		return nil, invalid("reason")
	}
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	a := c.asked
	if a == nil || a.id != p.ID {
		return nil, fmt.Errorf("%w: notification %d", state.ErrNotFound, p.ID)
	}
	c.asked = nil
	if p.Reason == api.NotifyShown {
		c.s.notices.shown = time.Now()
	}
	a.answer <- p.Reason
	return nil, nil
}
