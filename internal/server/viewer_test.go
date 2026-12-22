package server

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func TestFocusWithoutViewMovesTheLastActiveClient(t *testing.T) {
	s := startServer(t, newFake())
	command := s.connect()
	var first, second api.Created
	command.must(api.MethodSpaceCreate, api.SpaceCreate{}, &first)
	command.wantCode(api.CodeNotAttached, api.MethodPaneFocus, api.Target{ID: first.Pane})

	a, _ := s.attach(80, 24)
	b, _ := s.attach(80, 24)
	command.must(api.MethodSpaceCreate, api.SpaceCreate{}, &second)
	wantView := func(c *testClient, pane state.ID) {
		t.Helper()
		var st api.State
		c.must(api.MethodStateGet, nil, &st)
		if st.View.Pane != pane {
			t.Errorf("view shows %s, want %s", st.View.Pane, pane)
		}
	}
	command.must(api.MethodPaneFocus, api.Target{ID: second.Pane}, nil)
	wantView(b, second.Pane)
	wantView(a, first.Pane)

	a.must(api.MethodPaneInput, api.PaneInput{Pane: first.Pane, Data: []byte("x")}, nil)
	command.must(api.MethodSpaceSelect, api.Target{ID: second.Space}, nil)
	wantView(a, second.Pane)
}
