//go:build !windows

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/castrowithcee/qatlas-kit/ptytest"

	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// fakeSSH stands in for ssh in PATH. The host of the target says what happens,
// and the other machine is a directory of its own on this one.
const fakeSSH = `#!/bin/sh
previous=
for argument; do
	[ "$previous" = -- ] && target=$argument
	previous=$argument
done
case $target in
*missing*) echo "/bin/sh: 1: exec: qcrew: not found" >&2; exit 127 ;;
*locked*)
	if [ ! -e "$FAR/login" ]; then
		case " $* " in
		*" BatchMode=yes "*) echo "$target: Permission denied (publickey)." >&2; exit 255 ;;
		esac
		printf 'Password: ' >&2
		read -r password
		: > "$FAR/login"
		exit 0
	fi ;;
esac
echo $$ > "$FAR/ssh.pid"
path=$FAKE_BIN:$PATH
# A bare machine has no qcrew but the one below its home.
case $target in *bare*) path=/usr/bin:/bin ;; esac
export HOME=$FAR QCREW_HOME=$FAR/crew SHELL=/bin/sh PATH=$path
# What the transfer of the program meets: it breaks off, or arrives damaged.
case $previous in
*does\ not\ run*)
	case $target in
	*-cut.*) head -c 20 | /bin/sh -c "$previous"; exit ;;
	*-damaged.*) tr a b | /bin/sh -c "$previous"; exit ;;
	esac ;;
esac
exec /bin/sh -c "$previous"
`

// otherMachine puts the fake ssh into PATH and returns this machine and the
// other one.
func otherMachine(t *testing.T) (here, there store.Layout) {
	t.Helper()
	here = newHome(t)
	far, bin := shortDir(t), t.TempDir()
	there = store.Layout{Root: filepath.Join(far, "crew")}
	offline(t, there)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for name, script := range map[string]string{
		"ssh": fakeSSH, "qcrew": "#!/bin/sh\nexec " + remote.Word(exe) + ` test-qcrew "$@"` + "\n",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("FAR", far)
	t.Setenv("FAKE_BIN", bin)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Cleanup(func() {
		sessions, err := session.List(there)
		if err != nil {
			t.Error(err)
		}
		for _, one := range sessions {
			if s, err := session.Open(there, one.Name); err == nil && (one.Running || one.Orphaned) {
				if err := s.Stop(); err != nil {
					t.Log(err)
				}
			}
		}
	})
	return here, there
}

// machine runs "qcrew machine" without a terminal.
func machine(t *testing.T, wantCode int, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if code := RunMachine(args, strings.NewReader(""), &out, &out); code != wantCode {
		t.Fatalf("qcrew machine %v = %d, want %d: %s", args, code, wantCode, out.String())
	}
	return out.String()
}

func says(t *testing.T, got string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(got, part) {
			t.Errorf("got %q, want %q", got, part)
		}
	}
}

func runs(t *testing.T, l store.Layout, name string) bool {
	t.Helper()
	sessions, err := session.List(l)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range sessions {
		if s.Name == name {
			return s.Running
		}
	}
	return false
}

func TestMachineCommands(t *testing.T) {
	_, there := otherMachine(t)
	says(t, machine(t, 0, "list"), "No saved machines.")
	says(t, machine(t, 0, "list", "--json"), "[]")
	says(t, machine(t, 0, "status"), "No saved machines.")

	says(t, machine(t, 0, "add", "dev@example.com"), `Saved machine "example.com"`)
	if !runs(t, there, "default") {
		t.Error("add started no server there")
	}
	says(t, machine(t, 1, "add", "dev@example.com"), "already exists", "not saved")
	says(t, machine(t, 0, "add", "--session=work", "dev@example.com"), `"example.com/work"`)
	says(t, machine(t, 0, "list"), "example.com/work  dev@example.com  work", "enabled")
	var listed []remote.Machine
	if err := json.Unmarshal([]byte(machine(t, 0, "list", "--json")), &listed); err != nil || len(listed) != 2 {
		t.Fatal(listed, err)
	}

	says(t, machine(t, 1, "rename", "example.com", "--name", "example.com/work"), "already exists")
	says(t, machine(t, 0, "rename", listed[0].ID, "--name", "build"), `"build"`)
	says(t, machine(t, 0, "disable", "example.com/work"), "Disabled")
	says(t, machine(t, 0, "status"), "build\treachable", "example.com/work\tdisabled")
	says(t, machine(t, 0, "enable", "example.com/work"), "Enabled")
	says(t, machine(t, 0, "reconnect", "build"), "is reachable")

	work, err := session.Open(there, "work")
	if err != nil {
		t.Fatal(err)
	}
	if err := work.Stop(); err != nil {
		t.Fatal(err)
	}
	var rows []machineStatus
	if err := json.Unmarshal([]byte(machine(t, 1, "status", "--json")), &rows); err != nil || len(rows) != 2 {
		t.Fatal(rows, err)
	}
	if rows[0].Status != "reachable" || rows[1].Status != "error" ||
		!strings.Contains(rows[1].Error, "qcrew --remote dev@example.com --session work") {
		t.Errorf("status = %+v", rows)
	}
	says(t, machine(t, 1, "reconnect", "example.com/work"), "does not run there")
	if runs(t, there, "work") {
		t.Error("checking started a server")
	}

	says(t, machine(t, 0, "remove", "example.com/work"), "Removed", "keep running")
	for _, args := range [][]string{
		{"status", "gone"}, {"reconnect", "gone"}, {"remove", "gone"}, {"enable", "gone"}, {"disable", "gone"},
		{"rename", "gone", "--name", "x"},
	} {
		says(t, machine(t, 1, args...), `no such machine: "gone"`)
	}
}

// The wrong forms of add are from herdr (src/cli/machine.rs).
func TestMachineUsage(t *testing.T) {
	newHome(t)
	for _, args := range [][]string{
		{}, {"nope"}, {"list", "x"}, {"add"}, {"add", "--name", "a"}, {"add", "host", "--name"},
		{"add", "--name", "a", "--name", "b", "host"}, {"add", "host", "--session", "a", "--session", "b"},
		{"add", "host", "other"}, {"add", "--unknown", "host"}, {"rename", "host"}, {"remove"},
	} {
		says(t, machine(t, 2, args...), "usage:")
	}
	says(t, machine(t, 1, "add", "user:secret@example.com"), "password")
	says(t, machine(t, 1, "add", "example.com", "--session", "a;b"), "invalid session name", "not saved")
}

func TestMachineThatCannotBeUsed(t *testing.T) {
	here, _ := otherMachine(t)
	says(t, machine(t, 1, "add", "missing.example.com"), "qcrew is not installed there", "Install qcrew", "not saved")
	says(t, machine(t, 1, "add", "locked.example.com"), "Permission denied", "needs a terminal", "not saved")
	says(t, machine(t, 0, "list"), "No saved machines.")

	for _, host := range []string{"missing.example.com", "locked.example.com"} {
		if _, err := remote.Add(here, host, host, ""); err != nil {
			t.Fatal(err)
		}
	}
	says(t, machine(t, 1, "status"), "missing.example.com\terror", "not installed", "locked.example.com\tauth required")
	says(t, machine(t, 1, "reconnect", "locked.example.com"), "needs a terminal")
	if _, err := os.Stat(filepath.Join(os.Getenv("FAR"), "login")); err == nil {
		t.Error("something asked for a password without a terminal")
	}
}

// inTerminal runs the test program at a terminal.
func inTerminal(t *testing.T, args ...string) *ptytest.Terminal {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	term, err := ptytest.Start(ptytest.Command{
		Path: "/bin/sh", Args: append([]string{"-c", `"$0" "$@"; echo "code $?"; read line`, exe}, args...),
		Env: append(os.Environ(), "TERM=xterm-256color"), Dir: shortDir(t),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = term.Close() })
	return term
}

func expect(t *testing.T, term *ptytest.Terminal, text string) {
	t.Helper()
	if err := term.WaitForText(deadline, text); err != nil {
		t.Fatalf("%q: %v\n%q", text, err, term.Output())
	}
}

func send(t *testing.T, term *ptytest.Terminal, text string) {
	t.Helper()
	if _, err := term.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
}

func TestAddAsksInTheTerminal(t *testing.T) {
	_, there := otherMachine(t)
	startSession(t, there, "alpha")
	startSession(t, there, "beta")
	term := inTerminal(t, "test-machine", "add", "locked.example.com")
	expect(t, term, "Password:")
	send(t, term, "secret\n")
	expect(t, term, "2) beta")
	expect(t, term, "nothing to cancel: ")
	send(t, term, "2\n")
	expect(t, term, `Saved machine "locked.example.com/beta"`)
	expect(t, term, "code 0")
}

func TestRemoteSessionGoesOn(t *testing.T) {
	here, there := otherMachine(t)
	const reopened = "qcrew --remote dev@example.com --session work"
	open := func(args ...string) *ptytest.Terminal {
		term := inTerminal(t, append([]string{"test-remote", "--remote", "dev@example.com", "--session", "work"}, args...)...)
		expect(t, term, "\x1b[?1049h")
		return term
	}

	term := open()
	send(t, term, "echo far-$((6*7))\r")
	expect(t, term, "far-42")
	send(t, term, "\x02q")
	expect(t, term, `Detached. The session "work" on dev@example.com keeps running.`)
	expect(t, term, "code 0")
	if !runs(t, there, "work") {
		t.Fatal("the session ended with the client")
	}
	if sessions, err := session.List(here); err != nil || len(sessions) != 0 {
		t.Error("this machine has sessions of its own:", sessions, err)
	}

	// The keys of the target apply when asked for.
	config := "format: 1\nagent_rules_update: false\nkeys:\n  prefix: ctrl+a\n"
	if err := os.WriteFile(there.ConfigFile(), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	term = open("--remote-keybindings", "server")
	expect(t, term, "far-42")
	send(t, term, "\x01q")
	expect(t, term, "keeps running")

	term = open()
	expect(t, term, "far-42")
	b, err := os.ReadFile(filepath.Join(os.Getenv("FAR"), "ssh.pid"))
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	expect(t, term, "Open it again with: "+reopened)
	expect(t, term, "code 1")
	if !runs(t, there, "work") {
		t.Error("the session ended with the connection")
	}
}
