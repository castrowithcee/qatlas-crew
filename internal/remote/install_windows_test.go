package remote

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// execute runs a command line of this package with stdin and returns its status and what it says.
func execute(t *testing.T, line string, stdin []byte) (status int, stderr string) {
	t.Helper()
	words := strings.Fields(line)
	cmd := exec.Command(words[0], words[1:]...)
	var said bytes.Buffer
	cmd.Stdin, cmd.Stderr = bytes.NewReader(stdin), &said
	err := cmd.Run()
	var failed *exec.ExitError
	if err != nil && !errors.As(err, &failed) {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), said.String()
}

// checkFiles wants just these files below dir, with these contents by their name.
func checkFiles(t *testing.T, dir string, want map[string]string) {
	t.Helper()
	got := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		got[filepath.Base(path)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range want {
		if got[name] != text {
			t.Errorf("%s has %d bytes, want %d", name, len(got[name]), len(text))
		}
		delete(got, name)
	}
	for name := range got {
		t.Error("left behind:", name)
	}
}

func TestWindowsInstallWithCompanions(t *testing.T) {
	prefix := filepath.Join(t.TempDir(), "Jörg O’Neil's & Söhne")
	i := installation{filepath.Join(prefix, "bin", "qcrew.exe"), []string{licenseFile, "share/doc/qcrew/x"}, "token", ""}
	scripts := windowsInstall(i)
	contents := func(want map[string]string) {
		t.Helper()
		checkFiles(t, prefix, want)
	}
	run := func(line string, stdin []byte, want string) {
		t.Helper()
		status, said := execute(t, line, stdin)
		if (status != 0) != (want != "") || !strings.Contains(said, want) {
			t.Fatalf("status %d, want one for %q: %s", status, want, said)
		}
	}
	if err := os.MkdirAll(filepath.Dir(i.dest), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(i.dest, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	send := func() {
		for _, name := range i.files {
			body := []byte("new\r\n" + name)
			run(scripts.receive(name, Sum(body)), body, "")
		}
	}
	send()
	run(scripts.discard(), nil, "")
	contents(map[string]string{"qcrew.exe": "old"})

	send()
	run(scripts.commit(Sum([]byte("no program"))), []byte("no program"), "does not run there")
	run(scripts.discard(), nil, "")
	contents(map[string]string{"qcrew.exe": "old"})

	// Without the new program at its place, the one before comes back.
	run(powershell(scripts.paths()+"$n=\"$d$new\"\n"+replaceWindows), nil, "qcrew.exe.new-token")
	contents(map[string]string{"qcrew.exe": "old"})

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(envFake, "run") // or the program would run these tests
	send()
	i.replaces = Sum([]byte("another"))
	run(windowsInstall(i).commit(Sum(program)), program, changedThere)
	run(scripts.discard(), nil, "")
	contents(map[string]string{"qcrew.exe": "old"})

	send()
	i.replaces = Sum([]byte("old"))
	run(windowsInstall(i).commit(Sum(program)), program, "")
	contents(map[string]string{"qcrew.exe": string(program), "LICENSE": "new\r\n" + licenseFile, "x": "new\r\nshare/doc/qcrew/x"})
}
