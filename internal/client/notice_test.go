package client

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func TestNoticeOnConnectAndLater(t *testing.T) {
	s, conn := clienttest.Start(t, oneSpace)
	s.Notify("from the start")
	c, err := Attach(conn, api.Size{Cols: 80, Rows: 24}, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	if got := c.Notice(); got != "from the start" {
		t.Errorf("got %q on connecting", got)
	}
	for _, want := range []string{"later", ""} {
		s.Notify(want)
		testutil.WaitFor(t, deadline, "the notice", func() bool {
			if err := c.Sync(); err != nil {
				t.Fatal(err)
			}
			return c.Notice() == want
		})
	}
}
