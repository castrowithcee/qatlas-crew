//go:build linux || darwin

package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// A shell that reports nothing comes back where it was, and a split of its
// pane starts there too.
func TestDirectoryOfAShellIsRestored(t *testing.T) {
	dir, sub := t.TempDir(), t.TempDir()
	want, err := os.Stat(sub)
	if err != nil {
		t.Fatal(err)
	}
	same := func(got string) bool {
		st, err := os.Stat(got)
		return err == nil && os.SameFile(want, st)
	}
	s := startSaved(t, pty.Native{}, dir, 10*time.Millisecond)
	c, _ := s.attach(80, 24)
	home := t.TempDir()
	made := c.space(api.Launch{Command: []string{"/bin/sh"}, Dir: home, Env: []string{"HOME=" + home, "ENV="}})
	c.typeText(made.Pane, "cd '"+sub+"'\r")
	testutil.WaitFor(t, deadline, "the directory to be saved", func() bool {
		return strings.Contains(savedState(dir), `"dir":`) && !strings.Contains(savedState(dir), home)
	})
	s.stop()

	fake := newFake()
	s = startSaved(t, fake, dir, time.Hour)
	if got := fake.next(t).opts.Dir; !same(got) {
		t.Errorf("restored in %q, want %q", got, sub)
	}
}

func TestSplitStartsWhereTheShellIs(t *testing.T) {
	sub := t.TempDir()
	s := startServer(t, pty.Native{})
	c, _ := s.attach(80, 24)
	home := t.TempDir()
	env := []string{"HOME=" + home, "ENV="}
	made := c.space(api.Launch{Command: []string{"/bin/sh"}, Dir: home, Env: env})
	c.typeText(made.Pane, "cd '"+sub+"' && echo mo''ved\r")
	c.waitScreen(made.Pane, "moved")
	var second api.Created
	c.must(api.MethodPaneSplit, api.PaneSplit{Pane: made.Pane, Direction: api.Down, Launch: api.Launch{
		Command: []string{"/bin/sh", "-c", `test "$(pwd -P)" = "$(cd "$SUB" && pwd -P)" && echo same; read x`},
		Env:     append(env, "SUB="+sub),
	}}, &second)
	c.waitScreen(second.Pane, "same")
}

// The folder of a shell inside the shell counts, not only that of the first one.
func TestSplitFollowsANestedShell(t *testing.T) {
	sub := t.TempDir()
	s := startServer(t, pty.Native{})
	c, _ := s.attach(80, 24)
	home := t.TempDir()
	env := []string{"HOME=" + home, "ENV="}
	made := c.space(api.Launch{Command: []string{"/bin/sh"}, Dir: home, Env: env})
	c.typeText(made.Pane, "/bin/sh\r")
	c.typeText(made.Pane, "cd '"+sub+"' && echo mo''ved\r")
	c.waitScreen(made.Pane, "moved")
	var second api.Created
	c.must(api.MethodPaneSplit, api.PaneSplit{Pane: made.Pane, Direction: api.Down, Launch: api.Launch{
		Command: []string{"/bin/sh", "-c", `test "$(pwd -P)" = "$(cd "$SUB" && pwd -P)" && echo same; read x`},
		Env:     append(env, "SUB="+sub),
	}}, &second)
	c.waitScreen(second.Pane, "same")
}

func TestMissingShellNamesTheReason(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(file, []byte("format: 1\ndefault_shell: /no/such/shell\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	s := serveOn(t, pty.Native{}, addr, l, nil, func(o *Options) { o.ConfigFile = file })
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{Dir: t.TempDir()})
	c.waitScreen(made.Pane, "/no/such/shell")
	if info := s.pane(made.Pane).information(); info.Status != api.StatusFailed || !info.Retry {
		t.Errorf("pane %+v", info)
	}
}
