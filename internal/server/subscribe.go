package server

import "github.com/castrowithcee/qatlas-crew/internal/api"

func init() { methods[api.MethodEventsSubscribe] = handle((*client).subscribe) }

// subscribe starts the sender of an attached client for one without a view: it
// gets events, and state.reset for lost ones, but no screens.
func (c *client) subscribe(p api.EventsSubscribe) (any, error) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	if c.attached || c.subscribed {
		return nil, invalid("the connection gets events already")
	}
	c.subscribed, c.sending = true, true
	c.seq = c.s.session.EventSeq
	if p.After != nil {
		c.seq = *p.After
	}
	poke(c.wake)
	// The answer must reach the client before the first event.
	c.after = func() {
		c.s.clientWork.Add(1)
		go c.send()
	}
	return api.Subscribed{Seq: c.seq}, nil
}

// poke wakes the goroutine behind a channel of capacity 1.
func poke(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}
