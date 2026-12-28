//go:build !windows

package cli

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/remote/setup"
)

// ownProgram names a qcrew that runs as the test binary, to be installed instead of a release.
func ownProgram(t *testing.T, version string) []byte {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program := []byte("#!/bin/sh\n# " + version + " abc\nexec " + remote.Word(exe) + ` test-qcrew "$@"` + "\n")
	file := filepath.Join(t.TempDir(), "qcrew")
	if err := os.WriteFile(file, program, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv(setup.EnvProgram, file)
	return program
}

// installed is the program on the other machine, "" without one. Nothing else may lie next to it.
func installed(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(os.Getenv("FAR"), ".local", "bin")
	entries, err := os.ReadDir(bin)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != "qcrew" {
			t.Error("left behind:", e.Name())
		}
	}
	b, err := os.ReadFile(filepath.Join(bin, "qcrew"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

// answers numbers the machines that answer saves.
var answers int

// answer runs "qcrew machine add" at a terminal and answers its questions.
func answer(t *testing.T, target, code string, dialog ...string) {
	t.Helper()
	answers++
	term := inTerminal(t, "test-machine", "add", target, "--session", "default", "--name", strconv.Itoa(answers))
	for i := 0; i < len(dialog); i += 2 {
		expect(t, term, dialog[i])
		if i+1 < len(dialog) {
			send(t, term, dialog[i+1])
		}
	}
	expect(t, term, "code "+code)
}

func TestInstallOnAnotherMachine(t *testing.T) {
	_, there := otherMachine(t)
	const target = "bare.example.com"
	first := ownProgram(t, "one")

	says(t, machine(t, 1, "add", target), "needs a terminal", "not saved")
	answer(t, target, "1", "needs its own qcrew", "\n", "nothing was installed")
	if installed(t) != "" {
		t.Fatal("installed without consent")
	}
	answer(t, target, "0", "Install qcrew", "y\n", "Saved machine")
	if installed(t) != string(first) {
		t.Fatal("not installed")
	}
	license := filepath.Join(os.Getenv("FAR"), ".local", "share", "doc", "qcrew", "LICENSE")
	if _, err := os.Stat(license); err != nil {
		t.Fatal(err)
	}
	says(t, machine(t, 0, "reconnect", strconv.Itoa(answers)), "is reachable") // the same version: no question

	// A program runs in the session, which the update and the restart must keep.
	tr := track(t)
	conn := connect(t, there, "default")
	launch := api.Launch{Command: []string{os.Args[0], "test-program", tr.addr}}
	if err := call(conn, api.MethodSpaceCreate, api.SpaceCreate{Launch: launch}, nil); err != nil {
		t.Fatal(err)
	}
	tr.waitLive(t, 1)
	server := serverPID(t, there, "default")

	second := ownProgram(t, "two")
	says(t, machine(t, 0, "add", target, "--name", "again"), "can be updated in a terminal")
	for _, broken := range []string{"bare-cut.example.com", "bare-damaged.example.com"} {
		answer(t, broken, "1", "Update qcrew", "y\n", "the checksum does not match")
		if installed(t) != string(first) {
			t.Fatal("changed by a broken transfer to", broken)
		}
	}
	answer(t, target, "0", "does not fit the one on this computer", "n\n", "stays as it is", "Saved machine")
	if installed(t) != string(first) {
		t.Fatal("updated without consent")
	}
	answer(t, "u@"+target, "0", "Update qcrew", "y\n", "Restart the server of default", "\n", "keeps running the version before")
	if installed(t) != string(second) || serverPID(t, there, "default") != server {
		t.Fatal("not updated, or the server was restarted without consent")
	}
	ownProgram(t, "three")
	answer(t, "v@"+target, "0", "Update qcrew", "y\n", "Restart the server", "y\n", `Session "default" restarted.`)
	if serverPID(t, there, "default") == server {
		t.Error("the server was not restarted")
	}
	tr.waitBeats(t)
	tr.waitLive(t, 1)
}

func TestForeignQcrewStays(t *testing.T) {
	otherMachine(t)
	ownProgram(t, "one")
	// The qcrew that the fake ssh finds in PATH was not installed by qcrew.
	says(t, machine(t, 0, "add", "dev@example.com"), "was not installed by qcrew", "Saved machine")
	if installed(t) != "" {
		t.Error("installed next to it")
	}
	bin := filepath.Join(os.Getenv("FAR"), ".local", "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	const other = "#!/bin/sh\necho qcrew v0.0.1\n"
	if err := os.WriteFile(filepath.Join(bin, "qcrew"), []byte(other), 0o700); err != nil {
		t.Fatal(err)
	}
	out := machine(t, 1, "add", "bare.example.com")
	if !strings.Contains(out, "was not installed by qcrew") || installed(t) != other {
		t.Error(out)
	}
}
