package server

import (
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func tempName() string {
	if runtime.GOOS == "windows" {
		return "TEMP"
	}
	return "TMPDIR"
}

// envOf is the value the program was given, the last one wins.
func givenEnv(env []string, name string) (value string) {
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, name+"="); ok {
			value = v
		}
	}
	return value
}

// withTemp is a server of a session whose folders are below a home of its own.
func withTemp(t *testing.T, session string, temp store.Temp) func(*Options) {
	return func(o *Options) {
		o.Session, o.TempDir, o.TempPathMax = session, temp.Dir, 4096
	}
}

func ownTemp(t *testing.T, name string) store.Temp {
	return store.Temp{Dir: store.Layout{Root: t.TempDir()}.Tmp(), Session: name + "-" + strconv.Itoa(os.Getpid())}
}

func gone(t *testing.T, dir string) {
	t.Helper()
	testutil.WaitFor(t, deadline, "the folder gone", func() bool {
		_, err := os.Lstat(dir)
		return os.IsNotExist(err)
	})
}

func kept(t *testing.T, dirs ...string) {
	t.Helper()
	for _, dir := range dirs {
		if _, err := os.Stat(dir); err != nil {
			t.Error(err)
		}
	}
}

func TestTempFolderOfATerminal(t *testing.T) {
	temp := ownTemp(t, "temp-pane")
	fake := newFake()
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	s := serveOn(t, fake, addr, l, nil, withTemp(t, temp.Session, temp))
	c, _ := s.attach(80, 24)
	first := c.space(api.Launch{})
	env := fake.next(t).opts.Env
	dir := temp.Path(string(first.Pane))
	if givenEnv(env, tempName()) != dir || givenEnv(env, "CLAUDE_CODE_TMPDIR") != dir {
		t.Fatalf("environment %q, want %s", env, dir)
	}
	second := c.space(api.Launch{Env: []string{tempName() + "=mine"}})
	term := fake.next(t)
	if got := givenEnv(term.opts.Env, tempName()); got != "mine" {
		t.Errorf("own value lost: %q", got)
	}
	kept(t, dir, temp.Path(string(second.Pane)))
	c.must(api.MethodPaneClose, api.Target{ID: first.Pane}, nil)
	gone(t, dir)
	kept(t, temp.Path(string(second.Pane)))
	term.exit(pty.Result{}) // closes the pane
	gone(t, temp.Path(string(second.Pane)))
}

func TestTempFolderSwitchedOffOrTooLong(t *testing.T) {
	temp := ownTemp(t, "temp-off")
	config := t.TempDir() + "/config.yaml"
	if err := os.WriteFile(config, []byte("format: 1\nterminal_temp_folder: false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*Options){
		func(o *Options) { o.ConfigFile = config },
		func(o *Options) { o.TempPathMax = 10 },
	} {
		fake := newFake()
		addr := testAddr(t)
		l, err := proto.Listen(addr)
		if err != nil {
			t.Fatal(err)
		}
		s := serveOn(t, fake, addr, l, nil, withTemp(t, temp.Session, temp), change)
		c, _ := s.attach(80, 24)
		c.space(api.Launch{})
		env := fake.next(t).opts.Env
		if givenEnv(env, tempName()) != "" || givenEnv(env, "CLAUDE_CODE_TMPDIR") != "" {
			t.Errorf("environment %q", env)
		}
	}
	if _, err := os.Lstat(temp.Dir); !os.IsNotExist(err) {
		t.Errorf("tmp was made: %v", err)
	}
}

// The next server removes the folders that have no terminal, and only its own.
func TestTempFoldersAfterTheServer(t *testing.T) {
	temp := ownTemp(t, "temp-next")
	other := store.Temp{Dir: temp.Dir, Session: "other"}
	fake := newFake()
	h := startHolder(t, fake, 0)
	s := h.server(withTemp(t, temp.Session, temp))
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	fake.next(t)
	s.leave()

	var stale, foreign string
	for of, into := range map[store.Temp]*string{temp: &stale, other: &foreign} {
		dir, err := of.Create("pn_zz", 4096)
		if err != nil {
			t.Fatal(err)
		}
		*into = dir
	}
	s = h.server(withTemp(t, temp.Session, temp))
	gone(t, stale)
	kept(t, temp.Path(string(made.Pane)), foreign)
	if panes := s.connect().state().Panes; !slices.ContainsFunc(panes, func(p api.Pane) bool { return p.ID == state.ID(made.Pane) }) {
		t.Errorf("panes %+v", panes)
	}
}
