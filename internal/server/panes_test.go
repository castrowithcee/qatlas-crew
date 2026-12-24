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
	term.waitSize(t, 47, 28)
	other := fake.next(t)
	other.waitSize(t, 47, 28)
	reload("pane_gaps: false\n", state.Framing{NoGaps: true})
	term.waitSize(t, 48, 28)
	other.waitSize(t, 47, 28)
	reload("pane_outer_borders: false\n", state.Framing{NoOuter: true})
	term.waitSize(t, 48, 30)
	reload("pane_borders: off\n", state.Framing{Borders: state.FrameOff})
	term.waitSize(t, 48, 30)
	other.waitSize(t, 49, 30)

	problems := reload("pane_gaps: 3\n", state.Framing{})
	if len(problems) != 1 || !strings.HasPrefix(problems[0], "config.yaml:2: pane_gaps") {
		t.Errorf("problems %v", problems)
	}
	term.waitSize(t, 47, 28)
}
