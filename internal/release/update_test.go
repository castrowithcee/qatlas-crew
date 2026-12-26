package release

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/selfupdate"

	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/testutil/testrelease"
)

const (
	deadline = time.Minute
	// envStep chooses the transitions of a test binary that was installed as qcrew.
	envStep    = "QCREW_TEST_STEP"
	oldVersion = "v0.0.1"
	newVersion = "v0.0.2"
	oldProgram = "the program before"
)

// standInVersion is the version that the test binary names as its own.
const standInVersion = "v0.0.0-test.1"

// TestMain lets the test binary be the program of a release.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version":
			fmt.Println(program + " " + standInVersion + " (stand-in)")
			os.Exit(0)
		case TransitionCommand:
			os.Exit(transitionStep(testRegister(os.Getenv(envStep)), os.Stderr))
		case "hold":
			hold()
		}
	}
	os.Exit(m.Run())
}

// hold runs until its input ends and answers each line with where it is installed.
func hold() {
	fmt.Println("up")
	for in := bufio.NewScanner(os.Stdin); in.Scan(); {
		fmt.Println(executable())
	}
	os.Exit(0)
}

// installation is a prefix as the installer leaves it, with program in it.
type installation struct {
	t      *testing.T
	prefix string
	server *testrelease.Server
	up     *Updater
	// unblock takes back what blockProgram did.
	unblock func()
}

func install(t *testing.T, program []byte) *installation {
	t.Helper()
	prefix, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	i := &installation{t: t, prefix: prefix, server: testrelease.New(t), unblock: func() {}}
	files := testrelease.Files(oldVersion)
	files[testrelease.Program()] = program
	for name, body := range files {
		path := i.path(name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, body, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	i.trust(i.server.Key())
	return i
}

func (i *installation) path(name string) string {
	return filepath.Join(i.prefix, filepath.FromSlash(name))
}

func (i *installation) program() string { return i.path(testrelease.Program()) }

func (i *installation) trust(key string) {
	i.t.Helper()
	up, err := newUpdater(i.server.API(), key, oldVersion, i.program())
	if err != nil {
		i.t.Fatal(err)
	}
	i.up = up
}

// wantVersion checks that the prefix holds the files of version and nothing else but the program.
func (i *installation) wantVersion(version string) {
	i.t.Helper()
	// Windows keeps a program that has just run in use for a moment.
	testutil.WaitFor(i.t, deadline, "the clean-up", func() bool { return selfupdate.CleanupLeftovers(i.program()) == nil })
	want := testrelease.Files(version)
	names := append(slices.Collect(maps.Keys(want)), testrelease.Program())
	slices.Sort(names)
	var got []string
	err := filepath.WalkDir(i.prefix, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(i.prefix, path)
			got = append(got, filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		i.t.Fatal(err)
	}
	slices.Sort(got)
	if !slices.Equal(got, names) {
		i.t.Errorf("installed are %v, want %v", got, names)
	}
	for name, body := range want {
		if b, err := os.ReadFile(i.path(name)); err != nil || string(b) != string(body) {
			i.t.Errorf("%s is %q, %v, want %q", name, b, err, body)
		}
	}
}

func (i *installation) wantOld() {
	i.t.Helper()
	i.wantVersion(oldVersion)
	if b, err := os.ReadFile(i.program()); err != nil || string(b) != oldProgram {
		i.t.Errorf("the program before is gone: %d bytes, %v", len(b), err)
	}
}

func testBinary(t *testing.T) []byte {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func testHome(t *testing.T) store.Layout {
	t.Helper()
	l := store.Layout{Root: filepath.Join(t.TempDir(), "crew")}
	t.Setenv(store.EnvHome, l.Root)
	return l
}

func TestUpdate(t *testing.T) {
	l := testHome(t)
	t.Setenv(envStep, "ok")
	i := install(t, []byte(oldProgram))
	ctx := t.Context()
	if latest, newer, err := i.up.Check(ctx); err != nil || newer || latest != oldVersion {
		t.Errorf("without a release: %s, %v, %v", latest, newer, err)
	}
	program := testBinary(t)
	i.server.Publish("v0.0.3-rc.1", program)
	i.server.Publish(newVersion, program)
	latest, newer, err := i.up.Check(ctx)
	if err != nil || !newer || latest != newVersion {
		t.Fatalf("check: %s, %v, %v", latest, newer, err)
	}
	var loaded, total int64
	if err := i.up.Install(ctx, latest, func(done, all int64) { loaded, total = done, all }); err != nil {
		t.Fatal(err)
	}
	if loaded == 0 || loaded != total {
		t.Errorf("progress ended at %d of %d", loaded, total)
	}
	i.wantVersion(newVersion)
	if b, err := os.ReadFile(i.program()); err != nil || string(b) != string(program) {
		t.Errorf("the program is not the new one: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(l.State(), "steps")); err != nil || string(b) != "12" {
		t.Errorf("the transitions made %q, %v", b, err)
	}
}

// abortedUpdate is an update that ends early.
type abortedUpdate struct {
	program []byte
	spoil   func(map[string][]byte)
	prepare func(t *testing.T, i *installation) context.Context
	step    string
	want    string
	is      error
}

var abortedUpdates = map[string]abortedUpdate{
	"archive is missing": {spoil: func(a map[string][]byte) { a[testrelease.Archive(newVersion)] = nil }, want: "404"},
	"connection breaks": {want: "download archive", prepare: func(t *testing.T, i *installation) context.Context {
		i.server.OnAsset(func(w http.ResponseWriter, name string) bool {
			if name != testrelease.Archive(newVersion) {
				return false
			}
			w.Header().Set("Content-Length", "1000000")
			_, _ = w.Write(make([]byte, 1000))
			panic(http.ErrAbortHandler)
		})
		return t.Context()
	}},
	"cancelled": {is: context.Canceled, want: "canceled", prepare: func(t *testing.T, i *installation) context.Context {
		ctx, cancel := context.WithCancel(t.Context())
		i.server.OnAsset(func(_ http.ResponseWriter, name string) bool {
			if name == testrelease.Archive(newVersion) {
				cancel()
			}
			return false
		})
		return ctx
	}},
	"signed by another key": {want: "verify release", prepare: func(t *testing.T, i *installation) context.Context {
		i.trust(i.server.OtherKey())
		return t.Context()
	}},
	"checksums changed after signing": {want: "verify release", spoil: func(a map[string][]byte) {
		a[testrelease.Checksums] = append(a[testrelease.Checksums], '\n')
	}},
	"archive does not match": {want: "checksum", spoil: func(a map[string][]byte) {
		a[testrelease.Archive(newVersion)] = append(a[testrelease.Archive(newVersion)], 0)
	}},
	"program does not run": {program: []byte("nothing that runs"), want: "does not run on this machine"},
	"program cannot be replaced": {want: "install version", prepare: func(t *testing.T, i *installation) context.Context {
		i.blockProgram()
		return t.Context()
	}},
	"transition fails": {step: "fail", want: "no luck"},
}

// Whatever ends an update, the version before stays as it was.
func TestAbortedUpdate(t *testing.T) {
	good := testBinary(t)
	for name, tt := range abortedUpdates {
		t.Run(name, func(t *testing.T) {
			l := testHome(t)
			t.Setenv(envStep, tt.step)
			i := install(t, []byte(oldProgram))
			program := tt.program
			if program == nil {
				program = good
			}
			if tt.spoil == nil {
				tt.spoil = func(map[string][]byte) {}
			}
			i.server.Publish(newVersion, program, tt.spoil)
			ctx := t.Context()
			if tt.prepare != nil {
				ctx = tt.prepare(t, i)
			}
			err := i.up.Install(ctx, newVersion, nil)
			var unfinished *UnfinishedError
			if err == nil || errors.As(err, &unfinished) || !strings.Contains(err.Error(), tt.want) || tt.is != nil && !errors.Is(err, tt.is) {
				t.Errorf("error %v, want one with %q", err, tt.want)
			}
			i.unblock()
			i.wantOld()
			if _, err := os.Stat(filepath.Join(l.State(), "steps")); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("a transition was not taken back: %v", err)
			}
		})
	}
}

// blockProgram makes the replacement fail after everything was verified.
func (i *installation) blockProgram() {
	bin := filepath.Dir(i.program())
	i.up.client.BeforeReplace = func(context.Context, selfupdate.ReleaseFiles) error {
		if runtime.GOOS != "windows" {
			i.unblock = func() {
				_ = os.Chmod(bin, 0o755)
				left, _ := filepath.Glob(filepath.Join(bin, ".selfupdate-*")) // nobody could remove them either
				for _, name := range left {
					_ = os.Remove(name)
				}
			}
			return os.Chmod(bin, 0o500)
		}
		f, err := os.Open(i.program()) // Go does not allow others to rename an open file
		i.unblock = func() { _ = f.Close() }
		return err
	}
}

// A step that can neither finish nor go back leaves the new version, which tries again.
func TestUnfinishedTransition(t *testing.T) {
	testHome(t)
	t.Setenv(envStep, "stuck")
	i := install(t, []byte(oldProgram))
	i.server.Publish(newVersion, testBinary(t))
	err := i.up.Install(t.Context(), newVersion, nil)
	var unfinished *UnfinishedError
	if !errors.As(err, &unfinished) || !strings.Contains(err.Error(), "cannot go back") {
		t.Errorf("error %v", err)
	}
	if b, err := os.ReadFile(i.program()); err != nil || string(b) == oldProgram {
		t.Errorf("the new program is not installed: %v", err)
	}
}

// holding is a process of an installed program, as the holder of a session is.
type holding struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
}

func startHold(t *testing.T, program string) *holding {
	t.Helper()
	h := &holding{cmd: exec.Command(program, "hold")}
	var err error
	if h.in, err = h.cmd.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	out, err := h.cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	h.out = bufio.NewReader(out)
	if err := h.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.cmd.Process.Kill(); _ = h.cmd.Wait() })
	if line, err := h.out.ReadString('\n'); strings.TrimSpace(line) != "up" {
		t.Fatalf("%q, %v", line, err)
	}
	return h
}

// where asks the process for the path of the installed program.
func (h *holding) where() string {
	_, _ = io.WriteString(h.in, "\n")
	line, _ := h.out.ReadString('\n')
	return strings.TrimSpace(line)
}

// Programs of older versions run on through several updates, and on Windows their files go once they have ended.
func TestUpdatesWhileOldVersionsRun(t *testing.T) {
	testHome(t)
	t.Setenv(envStep, "")
	program := testBinary(t)
	i := install(t, program)
	link := i.program()
	if runtime.GOOS != "windows" { // symbolic links need a right there
		link = filepath.Join(t.TempDir(), "qcrew")
		if err := os.Symlink(i.program(), link); err != nil {
			t.Fatal(err)
		}
	}
	holds := []*holding{startHold(t, link)}
	for _, version := range []string{newVersion, "v0.0.3"} {
		i.server.Publish(version, program)
		if err := i.up.Install(t.Context(), version, nil); err != nil {
			t.Fatal(err)
		}
		for n, h := range holds {
			if got, want := h.where(), i.program()+" <nil>"; got != want {
				t.Errorf("process %d is installed at %q, want %q", n, got, want)
			}
		}
		holds = append(holds, startHold(t, i.program()))
	}
	aside := func() int {
		left, err := filepath.Glob(i.program() + ".old*")
		if err != nil {
			t.Fatal(err)
		}
		return len(left)
	}
	_ = selfupdate.CleanupLeftovers(i.program())
	if n := aside(); runtime.GOOS == "windows" && n != 2 {
		t.Errorf("%d programs are moved aside, want 2", n)
	}
	for _, h := range holds {
		_ = h.in.Close()
		if err := h.cmd.Wait(); err != nil {
			t.Errorf("a program did not run on: %v", err)
		}
	}
	i.wantVersion("v0.0.3")
}

func TestErrorsAreClean(t *testing.T) {
	i := install(t, []byte(oldProgram))
	i.server.Publish(newVersion, []byte("x"))
	i.server.OnAsset(func(w http.ResponseWriter, _ string) bool {
		conn, buf, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return true
		}
		_, _ = buf.WriteString("HTTP/1.1 500 \x1b]0;title\x07 \u202esdrawkcab\r\nContent-Length: 0\r\n\r\n")
		_ = buf.Flush()
		_ = conn.Close()
		return true
	})
	err := i.up.Install(t.Context(), newVersion, nil)
	if err == nil || !strings.Contains(err.Error(), "title") || strings.ContainsAny(err.Error(), "\x1b\x07\u202e") {
		t.Errorf("error %q", err)
	}
	i.wantOld()
}

func TestInstallable(t *testing.T) {
	i := install(t, []byte(oldProgram))
	if err := i.up.Installable(); err != nil {
		t.Errorf("as the installer leaves it: %v", err)
	}
	i.wantOld()
	if _, err := newUpdater(i.server.API(), i.server.Key(), "dev", i.program()); !errors.Is(err, ErrDevelopment) {
		t.Errorf("a development build: %v", err)
	}
	if runtime.GOOS != "windows" && os.Getuid() != 0 {
		if err := os.Chmod(filepath.Dir(i.program()), 0o500); err != nil {
			t.Fatal(err)
		}
		err := i.up.Install(t.Context(), newVersion, nil)
		if err == nil || !strings.Contains(err.Error(), "cannot write") {
			t.Errorf("a folder of somebody else: %v", err)
		}
		if err := os.Chmod(filepath.Dir(i.program()), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	i.wantOld()
	if err := os.Remove(i.path(license)); err != nil {
		t.Fatal(err)
	}
	if err := i.up.Install(t.Context(), newVersion, nil); err == nil || !strings.Contains(err.Error(), "installer") {
		t.Errorf("not from the installer: %v", err)
	}
}
