package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// fakeHome makes a folder the home folder of the test.
func fakeHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return home
}

func TestNewTabAndSpaceFollowTheLastUsedPane(t *testing.T) {
	home := fakeHome(t)
	first, second := t.TempDir(), t.TempDir()
	fake := newFake()
	s := startServer(t, fake)
	view, _ := s.attach(80, 24)
	script := s.connect()
	// started returns the folder the next program starts in.
	started := func() (string, *fakeTerm) {
		term := fake.next(t)
		return term.opts.Dir, term
	}

	var made api.Created
	script.must(api.MethodSpaceCreate, api.SpaceCreate{}, &made)
	if dir, _ := started(); dir != home {
		t.Errorf("first space in %q, want the home folder", dir)
	}
	a := view.space(api.Launch{Dir: first})
	_, termA := started()
	view.waitStarted(a.Pane)
	termA.setDir(second)
	for _, c := range []struct {
		what, method string
		params       any
	}{
		{"tab of the space", api.MethodTabCreate, api.TabCreate{Space: a.Space}},
		{"tab without a space", api.MethodTabCreate, api.TabCreate{}},
		{"space", api.MethodSpaceCreate, api.SpaceCreate{}},
	} {
		var out api.Created
		script.must(c.method, c.params, &out)
		if dir, _ := started(); dir != second {
			t.Errorf("%s in %q, want %q", c.what, dir, second)
		}
		if c.what != "space" && out.Space != a.Space {
			t.Errorf("%s in space %s, want %s", c.what, out.Space, a.Space)
		}
	}
}

func TestSettingsOfNewPanes(t *testing.T) {
	home := fakeHome(t)
	followed, projects := t.TempDir(), filepath.Join(home, "Projects")
	if err := os.Mkdir(projects, 0o700); err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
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
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{Dir: followed})
	first := fake.next(t)
	if first.opts.Command != nil {
		t.Errorf("without settings the command is %q", first.opts.Command)
	}
	first.setDir(followed)
	split := func(pane state.ID) *fakeTerm {
		t.Helper()
		c.must(api.MethodConfigReload, nil, nil)
		c.must(api.MethodPaneSplit, api.PaneSplit{Pane: pane, Direction: api.Down}, nil)
		return fake.next(t)
	}
	for _, v := range []struct{ setting, want string }{
		{"follow", followed},
		{"home", home},
		{"current", cwd},
		{"~", home},
		{"~/Projects", projects},
		{`"."`, cwd},
		{"~/not-there", home},
	} {
		write("new_cwd: " + v.setting + "\n")
		if got := split(made.Pane).opts.Dir; got != v.want {
			t.Errorf("new_cwd %s: %q, want %q", v.setting, got, v.want)
		}
	}
	for _, mode := range []string{"non_login", "login"} {
		write("default_shell: my-shell\nshell_mode: " + mode + "\n")
		if got := split(made.Pane).opts.Command; len(got) == 0 || got[0] != "my-shell" {
			t.Errorf("shell_mode %s: command %q", mode, got)
		}
	}
}
