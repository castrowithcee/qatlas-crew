package doctor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/agent/integration"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// testDeps looks at an empty folder and an empty environment, never at the real ones.
func testDeps(t *testing.T) Deps {
	t.Helper()
	layout := store.Layout{Root: filepath.Join(t.TempDir(), "crew")}
	return Deps{
		Layout: layout, GOOS: runtime.GOOS, Version: "v1.2.0",
		Sessions:  func(context.Context) ([]Server, error) { return nil, nil },
		Renew:     func(string) error { return errors.New("not expected") },
		Tmux:      func(context.Context, ...string) (string, error) { return "", errors.New("no tmux") },
		FreeSpace: func(string) (uint64, error) { return spaceWarning, nil },
		Machines:  func() ([]remote.Machine, error) { return nil, nil },
		SSH:       func(m remote.Machine) remote.SSH { return remote.SSH{Target: m.Target, Layout: layout, ReadOnly: true} },
	}
}

func run(t *testing.T, d Deps, id string) []kit.Finding {
	t.Helper()
	r, err := New(d)
	if err != nil {
		t.Fatal(err)
	}
	report, err := r.Run(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return report.Findings
}

// one runs a check that is to report one finding of this severity.
func one(t *testing.T, d Deps, id string, severity kit.Severity) kit.Finding {
	t.Helper()
	fs := run(t, d, id)
	if len(fs) != 1 || fs[0].Severity != severity {
		t.Fatalf("%s: want one %s, got %+v", id, severity, fs)
	}
	f := fs[0]
	switch {
	case severity == kit.SeverityUnchecked && f.Reason == "":
		t.Errorf("%s: no reason", id)
	case severity != kit.SeverityOK && severity != kit.SeverityUnchecked && (f.Cause == "" || f.NextStep == ""):
		t.Errorf("%s: cause or next step missing: %+v", id, f)
	}
	return f
}

func write(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func program(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func TestPrograms(t *testing.T) {
	d := testDeps(t)
	one(t, d, "programs", kit.SeverityUnchecked)
	a, b := t.TempDir(), t.TempDir()
	write(t, filepath.Join(a, program("qcrew")), "", 0o700)
	d.Environ = []string{"PATH=" + a + string(os.PathListSeparator) + a}
	one(t, d, "programs", kit.SeverityOK)
	write(t, filepath.Join(b, program("qcrew")), "", 0o700)
	d.Environ = []string{"PATH=" + a + string(os.PathListSeparator) + b}
	if f := one(t, d, "programs", kit.SeverityWarning); !strings.Contains(f.Cause, b) {
		t.Errorf("cause %q does not name the second program", f.Cause)
	}
}

func TestTools(t *testing.T) {
	for _, name := range []string{"git", "ssh"} {
		d := testDeps(t)
		one(t, d, name, kit.SeverityUnchecked)
		dir := t.TempDir()
		d.Environ = []string{"PATH=" + dir}
		one(t, d, name, kit.SeverityError)
		write(t, filepath.Join(dir, program(name)), "", 0o700)
		one(t, d, name, kit.SeverityOK)
	}
}

func TestServers(t *testing.T) {
	d := testDeps(t)
	sessions := []Server{{Session: "a", State: ServerRunning, Version: "v1.2.0"}}
	var fail error
	d.Sessions = func(context.Context) ([]Server, error) { return sessions, fail }
	one(t, d, "server", kit.SeverityOK)
	for state, want := range map[ServerState]kit.Severity{
		ServerInterrupted: kit.SeverityError, ServerOtherVersion: kit.SeverityError, ServerUnknown: kit.SeverityUnchecked,
	} {
		sessions[0].State = state
		if f := one(t, d, "server", want); f.Repair != nil {
			t.Errorf("state %d offers a repair", state)
		}
	}
	sessions[0] = Server{Session: "a", State: ServerRunning, Version: "v1.3.0"}
	if f := one(t, d, "server", kit.SeverityWarning); f.Repair != nil {
		t.Error("a newer server must stay")
	}
	fail = errors.New("broken")
	one(t, d, "server", kit.SeverityUnchecked)
}

func TestServerRepair(t *testing.T) {
	d := testDeps(t)
	version := "v1.1.0"
	d.Sessions = func(context.Context) ([]Server, error) {
		return []Server{{Session: "a", State: ServerRunning, Version: version}}, nil
	}
	var fail error = errors.New("busy")
	d.Renew = func(name string) error {
		if fail == nil && name == "a" {
			version = "v1.2.0"
		}
		return fail
	}
	f := one(t, d, "server", kit.SeverityWarning)
	if err := f.Repair.Run(context.Background()); err == nil {
		t.Fatal("want the failure of the repair")
	}
	one(t, d, "server", kit.SeverityWarning)
	fail = nil
	if err := f.Repair.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	one(t, d, "server", kit.SeverityOK)
}

func TestLocalSessionsOfAnEmptyFolder(t *testing.T) {
	d := testDeps(t)
	all, err := localSessions(context.Background(), d.Layout)
	if err != nil || len(all) != 0 {
		t.Fatalf("%v %v", all, err)
	}
}

func TestConfig(t *testing.T) {
	d := testDeps(t)
	one(t, d, "config", kit.SeverityOK) // no file
	write(t, d.Layout.ConfigFile(), "format: 1\n", 0o600)
	one(t, d, "config", kit.SeverityOK)
	write(t, d.Layout.ConfigFile(), "format: 1\ntheme: s3cret\n", 0o600)
	f := one(t, d, "config", kit.SeverityError)
	if strings.Contains(f.Cause, "s3cret") || !strings.Contains(f.Cause, "line 2") {
		t.Errorf("cause %q", f.Cause)
	}
}

func TestSpace(t *testing.T) {
	d := testDeps(t)
	free, err := uint64(spaceWarning), error(nil)
	d.FreeSpace = func(string) (uint64, error) { return free, err }
	one(t, d, "space", kit.SeverityOK)
	free = spaceWarning - 1
	one(t, d, "space", kit.SeverityWarning)
	free = spaceError - 1
	one(t, d, "space", kit.SeverityError)
	err = errors.New("unsupported")
	one(t, d, "space", kit.SeverityUnchecked)
	if n, err := freeSpace(t.TempDir()); err != nil || n == 0 {
		t.Errorf("free space of a real folder: %d %v", n, err)
	}
}

func TestTerminal(t *testing.T) {
	kitty, blocks, yes, no := tea.ImageProtocolKitty, tea.ImageProtocolHalfBlocks, true, false
	good := TerminalFacts{Colors: tui.ProfileTrueColor, Images: &kitty, ExtendedKeys: &yes}
	bad := TerminalFacts{Colors: tui.ProfileANSI256, Images: &blocks, ExtendedKeys: &no}
	with := func(facts TerminalFacts, err error, env []string, option string) Deps {
		d := testDeps(t)
		d.Environ = env
		d.Terminal = func(context.Context) (TerminalFacts, error) { return facts, err }
		d.Tmux = func(context.Context, ...string) (string, error) {
			if option == "" {
				return "", errors.New("no answer")
			}
			return option, nil
		}
		return d
	}
	plain, inTmux := []string{"TERM_PROGRAM=ghostty"}, []string{"TMUX=/tmp/t,1,0"}
	one(t, with(good, nil, plain, ""), "colors", kit.SeverityOK)
	one(t, with(bad, nil, plain, ""), "colors", kit.SeverityWarning)
	one(t, with(good, nil, plain, ""), "images", kit.SeverityOK)
	one(t, with(bad, nil, plain, ""), "images", kit.SeverityInfo)
	one(t, with(bad, nil, inTmux, "off"), "images", kit.SeverityWarning)
	one(t, with(TerminalFacts{}, nil, plain, ""), "images", kit.SeverityUnchecked)
	one(t, with(good, nil, plain, ""), "keys", kit.SeverityOK)
	one(t, with(bad, nil, plain, ""), "keys", kit.SeverityWarning)
	one(t, with(TerminalFacts{}, nil, plain, ""), "keys", kit.SeverityUnchecked)
	one(t, with(good, nil, inTmux, "on"), "keys", kit.SeverityOK)
	one(t, with(good, nil, inTmux, "off"), "keys", kit.SeverityWarning)
	one(t, with(good, nil, inTmux, ""), "keys", kit.SeverityUnchecked)
	one(t, with(good, nil, plain, ""), "clipboard", kit.SeverityOK)
	one(t, with(good, nil, inTmux, "on"), "clipboard", kit.SeverityOK)
	one(t, with(good, nil, inTmux, "external"), "clipboard", kit.SeverityWarning)
	one(t, with(good, nil, inTmux, ""), "clipboard", kit.SeverityUnchecked)
	one(t, with(good, nil, nil, ""), "clipboard", kit.SeverityUnchecked)
	for _, id := range []string{"colors", "clipboard", "images", "keys"} {
		one(t, testDeps(t), id, kit.SeverityUnchecked) // no terminal
		one(t, with(good, errors.New("gone"), plain, ""), id, kit.SeverityUnchecked)
	}
}

func TestProbe(t *testing.T) {
	var m tea.Model = probe{}
	m, _ = m.Update(tea.ImageSupportMsg{Protocol: tea.ImageProtocolSixel})
	facts := func(m tea.Model) TerminalFacts {
		p := m.(probe)
		return NewTerminalFacts("linux", tui.ProfileTrueColor, p.images, p.keys)
	}
	silent := facts(m)
	if silent.Images == nil || silent.ExtendedKeys == nil || *silent.ExtendedKeys {
		t.Errorf("no answer about keys: %+v", silent)
	}
	m, cmd := m.Update(tea.KeyboardEnhancementsMsg{})
	if f := facts(m); f.ExtendedKeys == nil || !*f.ExtendedKeys || cmd == nil {
		t.Errorf("%+v", f)
	}
	if f := facts(probe{}); f.ExtendedKeys != nil || f.Images != nil {
		t.Errorf("a silent terminal says nothing: %+v", f)
	}
	if _, err := ProbeTerminal(nil, nil, nil)(context.Background()); err == nil {
		t.Error("want an error without a terminal")
	}
}

func TestStartedTellsEachCheckThatRuns(t *testing.T) {
	d := testDeps(t)
	var titles []string
	d.Started = func(title string, step, all int) {
		if step != len(titles) || all <= step {
			t.Errorf("%s is step %d of %d after %d", title, step, all, len(titles))
		}
		titles = append(titles, title)
	}
	r, err := New(d)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	// The one that needs ssh, the last, does not run without it.
	if len(titles) < 10 || titles[0] != "qcrew in PATH" {
		t.Errorf("started %q", titles)
	}
}

func TestServersAreRepairedLast(t *testing.T) {
	fix := &kit.Repair{Run: func(context.Context) error { return nil }}
	r := kit.Report{Findings: []kit.Finding{
		{ID: "server.a", Check: "server", Repair: fix}, {ID: "git", Check: "git"}, {ID: "server.b", Check: "server", Repair: fix},
		{ID: "rights", Check: "rights", Repair: fix}, {ID: "root", Check: "root", Repair: &kit.Repair{NeedsRoot: true}},
	}}
	var ids []string
	for _, f := range Repairable(r) {
		ids = append(ids, f.ID)
	}
	if got := strings.Join(ids, " "); got != "rights server.a server.b" {
		t.Error(got)
	}
}

// agentHome has Claude Code with its integration installed.
func agentHome(t *testing.T) (Deps, string) {
	t.Helper()
	home := t.TempDir()
	d := testDeps(t)
	d.Environ = []string{"HOME=" + home, "USERPROFILE=" + home}
	if err := os.Mkdir(filepath.Join(home, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	changes, err := integration.Install(integration.FromEnviron(d.GOOS, d.Environ), "claude")
	if err != nil {
		t.Fatal(err)
	}
	return d, changes[0].Path
}

func TestIntegrations(t *testing.T) {
	one(t, testDeps(t), "integrations", kit.SeverityUnchecked) // no home folder
	d, script := agentHome(t)
	one(t, d, "integrations", kit.SeverityOK)
	old, err := os.ReadFile(script)
	if err != nil {
		t.Fatal(err)
	}
	write(t, script, string(old)+"\n# changed\n", 0o700)
	f := one(t, d, "integrations", kit.SeverityWarning)
	if err := f.Repair.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	one(t, d, "integrations", kit.SeverityOK)
}

// An agent that is on the machine but has no settings folder is not in use. Broken settings in one are a finding.
func TestUnusedIntegrations(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"claude", "codex", "claude.exe", "codex.exe"} {
		write(t, filepath.Join(bin, name), "", 0o700)
	}
	d := testDeps(t)
	d.Environ = []string{"HOME=" + home, "USERPROFILE=" + home, "PATH=" + bin}
	one(t, d, "integrations", kit.SeverityOK)
	if err := os.Mkdir(filepath.Join(home, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(home, ".claude", "settings.json"), "{", 0o600)
	one(t, d, "integrations", kit.SeverityUnchecked)
}

func TestIntegrationRepairFails(t *testing.T) {
	d, script := agentHome(t)
	old, err := os.ReadFile(script)
	if err != nil {
		t.Fatal(err)
	}
	write(t, script, string(old)+"\n# changed\n", 0o700)
	f := one(t, d, "integrations", kit.SeverityWarning)
	write(t, script, "somebody else's file\n", 0o700)
	if err := f.Repair.Run(context.Background()); err == nil {
		t.Fatal("want the failure of the repair")
	}
}

func TestCheckingChangesNothing(t *testing.T) {
	d := testDeps(t)
	d.Sessions = func(ctx context.Context) ([]Server, error) { return localSessions(ctx, d.Layout) }
	d.Machines = func() ([]remote.Machine, error) { return remote.Saved(d.Layout) }
	r, err := New(d)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(d.Layout.Root); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the data folder was made: %v", err)
	}
}

func TestLocal(t *testing.T) {
	t.Setenv(store.EnvHome, t.TempDir())
	d, err := Local()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(d); err != nil {
		t.Fatal(err)
	}
	if _, err := New(Deps{}); err == nil {
		t.Error("want an error for missing dependencies")
	}
}
