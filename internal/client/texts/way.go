package texts

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// way is what one call has on its way at the server.
type way struct {
	*Texts
	closing sync.WaitGroup
}

// enter waits until another text may be on its way.
func (t *Texts) enter(ctx context.Context) (*way, error) {
	select {
	case t.running <- struct{}{}:
		return &way{Texts: t}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// leave makes room for another one, once the server knows what was given up.
func (w *way) leave() {
	go func() {
		w.closing.Wait()
		<-w.running
	}()
}

// giveUp tells the server that nobody wants a text any more.
func (w *way) giveUp(transfer uint64) {
	w.closing.Go(func() {
		_ = w.ask(context.Background(), api.MethodTextClose, api.FilesText{Transfer: transfer}, nil, nil)
	})
}

// late gives up a text that the server opens for a request that nobody waits for any more.
func (w *way) late(answer func() (json.RawMessage, error)) {
	w.closing.Go(func() {
		var opened api.FilesText
		raw, err := answer()
		if err == nil && json.Unmarshal(raw, &opened) == nil && opened.Transfer != 0 {
			w.giveUp(opened.Transfer)
		}
	})
}

// ask makes one request once the one before it is answered. If ctx ends before its own answer, late gets what waits for
// that.
func (t *Texts) ask(ctx context.Context, method string, params, out any, late func(answer func() (json.RawMessage, error))) error {
	select {
	case t.line <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	type answer struct {
		raw json.RawMessage
		err error
	}
	got := make(chan answer, 1)
	go func() {
		raw, err := t.c.Request(method, params)
		<-t.line
		got <- answer{raw, err}
	}()
	select {
	case a := <-got:
		if a.err == nil && out != nil && json.Unmarshal(a.raw, out) != nil {
			return errAnswer
		}
		return a.err
	case <-ctx.Done():
		if late != nil {
			late(func() (json.RawMessage, error) { a := <-got; return a.raw, a.err })
		}
		return ctx.Err()
	}
}
