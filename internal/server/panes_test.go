package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func TestPaneSettingsResizeRunningPrograms(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.yaml")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(file, []byte("format: 1\n"+text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("")
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	fake := newFake()
	s := serveOn(t, fake, addr, l, nil, func(o *Options) { o.ConfigFile = file })
	c, _ := s.attach(100, 30)
	made := c.space(api.Launch{})
	term := fake.next(t)
	term.waitSize(t, 99, 30)

	reload := func(text string, framing state.Framing) []string {
		t.Helper()
		write(text)
		var out api.ConfigReloaded
		c.must(api.MethodConfigReload, nil, &out)
		var st api.State
		c.must(api.MethodStateGet, nil, &st)
		if st.Framing != framing {
			t.Errorf("%q: clients are told %+v", text, st.Framing)
		}
		return out.Problems
	}
	reload("pane_scrollbars: false\n", state.Framing{})
	term.waitSize(t, 100, 30)
	reload("pane_borders: always\n", state.Framing{Borders: state.FrameAlways})
	term.waitSize(t, 97, 28)
	var second api.Created
	c.must(api.MethodPaneSplit, api.PaneSplit{Pane: made.Pane, Direction: api.Right}, &second)
	term.waitSize(t, 46, 28)
	other := fake.next(t)
	other.waitSize(t, 47, 28)
	reload("pane_borders: off\n", state.Framing{})
	term.waitSize(t, 48, 30)
	other.waitSize(t, 49, 30)
	// What files still have from the time of tabs with several panes says nothing any more.
	old := "pane_borders: always\npane_outer_borders: false\npane_gaps: false\n"
	if problems := reload(old, state.Framing{Borders: state.FrameAlways}); len(problems) != 0 {
		t.Errorf("problems %v", problems)
	}
	term.waitSize(t, 46, 28)

	problems := reload("pane_borders: 3\n", state.Framing{})
	if len(problems) != 1 || !strings.HasPrefix(problems[0], "config.yaml:2: pane_borders") {
		t.Errorf("problems %v", problems)
	}
	term.waitSize(t, 48, 30)
}

func TestPaneInsetMakesItsProgramNarrower(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c, _ := s.attach(100, 30)
	made := c.space(api.Launch{})
	term := fake.next(t)
	term.waitSize(t, 99, 30)
	var second api.Created
	c.must(api.MethodPaneSplit, api.PaneSplit{Pane: made.Pane, Direction: api.Right}, &second)
	term.waitSize(t, 48, 30)
	other := fake.next(t)
	other.waitSize(t, 49, 30)

	c.must(api.MethodPaneInset, api.PaneInset{Pane: made.Pane, Cols: 20}, nil)
	term.waitSize(t, 28, 30)
	other.waitSize(t, 49, 30)
	c.wantCode(api.CodeInvalid, api.MethodPaneInset, api.PaneInset{Pane: made.Pane, Cols: -1})
	c.wantCode(api.CodeNotFound, api.MethodPaneInset, api.PaneInset{Pane: "p_none", Cols: 1})

	// Of two clients the one that needs more gets it, for as long as it is there.
	guest, _ := s.attach(100, 30)
	guest.must(api.MethodPaneInset, api.PaneInset{Pane: made.Pane, Cols: 30}, nil)
	term.waitSize(t, 18, 30)
	guest.must(api.MethodClientBackground, api.ClientBackground{Background: true}, nil)
	term.waitSize(t, 28, 30)
	guest.must(api.MethodClientBackground, api.ClientBackground{}, nil)
	term.waitSize(t, 18, 30)
	_ = guest.conn.Close()
	term.waitSize(t, 28, 30)
	c.must(api.MethodPaneInset, api.PaneInset{Pane: made.Pane}, nil)
	term.waitSize(t, 48, 30)
}

func TestPaneInsetTakesRows(t *testing.T) {
	fake := newFake()
	s := startServer(t, fake)
	c, _ := s.attach(100, 30)
	pane := c.space(api.Launch{}).Pane
	term := fake.next(t)
	term.waitSize(t, 99, 30)
	c.must(api.MethodPaneInset, api.PaneInset{Pane: pane, Rows: 3}, nil)
	term.waitSize(t, 99, 27)
	c.wantCode(api.CodeInvalid, api.MethodPaneInset, api.PaneInset{Pane: pane, Rows: -1})

	// Of two clients in the foreground the larger inset counts, columns and rows for themselves.
	guest, _ := s.attach(100, 30)
	guest.must(api.MethodPaneInset, api.PaneInset{Pane: pane, Cols: 20, Rows: 1}, nil)
	term.waitSize(t, 79, 27)
	c.must(api.MethodClientBackground, api.ClientBackground{Background: true}, nil)
	term.waitSize(t, 79, 29)
	c.must(api.MethodClientBackground, api.ClientBackground{}, nil)
	term.waitSize(t, 79, 27)
	_ = guest.conn.Close()
	term.waitSize(t, 99, 27)
	c.must(api.MethodPaneInset, api.PaneInset{Pane: pane}, nil)
	term.waitSize(t, 99, 30)

	// Without the client the program has its rows again.
	c.must(api.MethodPaneInset, api.PaneInset{Pane: pane, Rows: 3}, nil)
	term.waitSize(t, 99, 27)
	stays, _ := s.attach(100, 30)
	_ = c.conn.Close()
	term.waitSize(t, 99, 30)
	_ = stays
}
