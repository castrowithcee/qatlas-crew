package session

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

func TestCheckName(t *testing.T) {
	tests := []struct {
		name          string
		unix, windows bool
	}{
		{"default", true, true},
		{"A-z_0.9", true, true},
		{".hidden", true, true},
		{"...", true, false},
		{strings.Repeat("a", 64), true, true},
		{strings.Repeat("a", 65), false, false},
		{"", false, false},
		{".", false, false},
		{"..", false, false},
		{"a/b", false, false},
		{`a\b`, false, false},
		{"a b", false, false},
		{"a:b", false, false},
		{"ä", false, false},
		{"a\n", false, false},
		{"con", true, false},
		{"Nul.txt", true, false},
		{"COM1", true, false},
		{"lpt9.log", true, false},
		{"com", true, true},
		{"com10", true, true},
		{"console", true, true},
		{"end.", true, false},
	}
	for _, tt := range tests {
		if err := checkName(tt.name, false); (err == nil) != tt.unix {
			t.Errorf("checkName(%q) = %v", tt.name, err)
		}
		if err := checkName(tt.name, true); (err == nil) != tt.windows {
			t.Errorf("checkName(%q) on Windows = %v", tt.name, err)
		}
	}
}

// testSession returns a session in a data directory with a short path.
func testSession(t *testing.T, name string) *Session {
	t.Helper()
	parent := ""
	if runtime.GOOS != "windows" {
		parent = "/tmp"
	}
	root, err := os.MkdirTemp(parent, "qc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	s, err := Open(store.Layout{Root: root}, name)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.layout.Ensure(); err != nil {
		t.Fatal(err)
	}
	return s
}

func write(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	check := func(want bool) {
		t.Helper()
		if got, err := isLocked(path); err != nil || got != want {
			t.Errorf("isLocked = %v, %v, want %v", got, err, want)
		}
	}
	check(false) // no file
	f, err := tryLock(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := writePID(f); err != nil {
		t.Fatal(err)
	}
	check(true)
	if _, err := tryLock(path); !errors.Is(err, errLocked) {
		t.Errorf("second lock: %v", err)
	}
	if got := describeHolder(path); !strings.HasPrefix(got, "process ") {
		t.Errorf("holder = %q", got) // readable although locked
	}
	f.Close()
	check(false)
	f, err = takeLock(path, time.Second, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func TestDeleteRemovesOnlyItsOwnFiles(t *testing.T) {
	s := testSession(t, "a")
	other, err := Open(s.layout, "a.log")
	if err != nil {
		t.Fatal(err)
	}
	mine := []string{s.LogFile(), s.LogFile() + oldLog, s.lockFile(), s.holderLock(), filepath.Join(s.dir(), "saved")}
	rest := []string{other.LogFile(), other.LogFile() + oldLog, other.lockFile(), other.holderLock(), filepath.Join(other.dir(), "saved"),
		s.layout.ConfigFile()}
	for _, f := range slices.Concat(mine, rest) {
		write(t, f)
	}

	lock, err := tryLock(s.lockFile())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(); !errors.Is(err, ErrRunning) {
		t.Errorf("Delete while running: %v", err)
	}
	if got, err := List(s.layout); err != nil || !slices.Equal(got, []Info{{Name: "a", Running: true}, {Name: "a.log"}}) {
		t.Errorf("List = %v, %v", got, err)
	}
	lock.Close()
	if err := s.Delete(); err != nil {
		t.Fatal(err)
	}
	for _, f := range append(mine, s.dir()) {
		if _, err := os.Lstat(f); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s is left: %v", f, err)
		}
	}
	for _, f := range rest {
		if _, err := os.Lstat(f); err != nil {
			t.Error(err)
		}
	}
	if err := s.Delete(); !errors.Is(err, ErrUnknown) {
		t.Errorf("second Delete: %v", err)
	}
	if err := s.Stop(); !errors.Is(err, ErrUnknown) {
		t.Errorf("Stop of a deleted session: %v", err)
	}
	if err := other.Stop(); !errors.Is(err, ErrNotRunning) {
		t.Errorf("Stop of a stopped session: %v", err)
	}
}

func TestOtherSpellingIsNotTheSameSession(t *testing.T) {
	s := testSession(t, "work")
	write(t, filepath.Join(s.dir(), "saved"))
	other, err := Open(s.layout, "Work")
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Delete(); err == nil {
		t.Error("another spelling was accepted")
	}
	if _, err := os.Stat(filepath.Join(s.dir(), "saved")); err != nil {
		t.Error(err)
	}
}

func TestLogStaysSmall(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	f, err := openLogFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := &logWriter{f: f, path: path, max: 100}
	line := bytes.Repeat([]byte("x"), 39)
	for range 6 {
		if _, err := w.Write(append(line, '\n')); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{path, path + oldLog} {
		st, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if st.Size() != 80 {
			t.Errorf("%s has %d bytes, want 80", p, st.Size())
		}
		if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
			t.Errorf("%s has mode %v", p, st.Mode())
		}
	}
}

func TestEnvironmentIsHandedOver(t *testing.T) {
	saved := os.Environ()
	defer func() {
		os.Clearenv()
		for _, kv := range saved {
			if k, v, ok := strings.Cut(kv, "="); ok && k != "" {
				os.Setenv(k, v)
			}
		}
	}()
	s := testSession(t, "env")
	addr, err := s.address()
	if err != nil {
		t.Fatal(err)
	}
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("wide ü ", 4000) // Windows allows 32767 characters
	env := []string{`=C:=C:\`, "QC_A=1=2", "QC_EMPTY=", "QC_1=" + long, "QC_2=" + long, "QC_3=" + long, "QC_LAST=" + long}
	if runtime.GOOS != "windows" {
		env = append(env, "QC_RAW=\xff\xfe")
	}
	offered := make(chan error, 1)
	go func() { offered <- offerEnvironment(l, env) }()
	os.Setenv("QC_GONE", "x")
	if err := AdoptEnvironment(addr); err != nil {
		t.Fatal(err)
	}
	if err := <-offered; err != nil {
		t.Error(err)
	}
	if os.Getenv("QC_A") != "1=2" || os.Getenv("QC_LAST") != long || os.Getenv("QC_GONE") != "" {
		t.Error("the environment differs")
	}
	if raw := os.Getenv("QC_RAW"); runtime.GOOS != "windows" && raw != "\xff\xfe" {
		t.Errorf("a value that is not UTF-8 became %q", raw)
	}
}

// A server of another version can neither be used nor be asked to stop, so the
// message must say what to do.
func TestServerWithAnotherProtocol(t *testing.T) {
	s := testSession(t, "old")
	write(t, filepath.Join(s.dir(), "saved"))
	lock, err := tryLock(s.lockFile())
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := writePID(lock); err != nil {
		t.Fatal(err)
	}
	addr, err := s.address()
	if err != nil {
		t.Fatal(err)
	}
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			rw, err := l.Accept()
			if err != nil {
				return
			}
			_, _ = proto.ServerHandshake(rw, proto.Hello{Version: proto.Version + 1, MinVersion: proto.Version + 1})
			_, _ = rw.Read(make([]byte, 1)) // the client has read the answer when it hangs up
			rw.Close()
		}
	}()
	_, startErr := s.Start()
	for what, err := range map[string]error{"Start": startErr, "Stop": s.Stop()} {
		if !errors.Is(err, errOtherVersion) || !strings.Contains(err.Error(), "end process ") ||
			!strings.Contains(err.Error(), "qcrew session restart old") {
			t.Errorf("%s: %v", what, err)
		}
	}
	// This one holds its programs itself, so it is not replaced.
	if err := s.Restart(); !errors.Is(err, errOtherVersion) || !strings.Contains(err.Error(), "cannot leave the programs") {
		t.Errorf("Restart: %v", err)
	}
	l.Close()
	<-done
}
