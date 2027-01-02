package client

import (
	"errors"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func TestWorkBesideTheClient(t *testing.T) {
	_, c := attach(t, oneSpace)
	failed := errors.New("failed")
	for _, want := range []error{nil, failed} {
		got := []error{}
		c.Do(func() error { _, err := c.Request(api.MethodStateGet, nil); return errors.Join(err, want) }, func(err error) { got = append(got, err) })
		testutil.WaitFor(t, deadline, "the end of the work", func() bool { _ = c.Sync(); return len(got) > 0 })
		if len(got) != 1 || !errors.Is(got[0], want) {
			t.Errorf("got %v, want %v", got, want)
		}
	}

	// What goes on when the client is left is answered with the requests, and only once.
	hold, ended := make(chan struct{}), make(chan struct{})
	var got []error
	c.Do(func() error { <-hold; close(ended); return nil }, func(err error) { got = append(got, err) })
	c.Close()
	c.GiveUp()
	close(hold)
	<-ended
	_ = c.Sync()
	c.Do(func() error { t.Error("it runs without a connection"); return nil }, func(err error) { got = append(got, err) })
	if len(got) != 2 || !errors.Is(got[0], ErrClosed) || !errors.Is(got[1], ErrClosed) {
		t.Errorf("got %v", got)
	}
}
