package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/remote/setup"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const (
	envFar      = "QCREW_TEST_FAR"       // the folder of the user on the other machine
	envFarShell = "QCREW_TEST_FAR_SHELL" // the shell of its SSH service: cmd or powershell
	envFarFault = "QCREW_TEST_FAR_FAULT" // what the transfer meets: cut or damaged
)

// Copies of the test program stand in for ssh and for the qcrew that is installed on the other machine.
// This runs before TestMain, which has the roles of a server.
func init() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	switch name := strings.ToLower(filepath.Base(exe)); {
	case name == "ssh.exe":
		code, err := playSSHService(os.Args[len(os.Args)-1])
		if err != nil {
			exitWith(err)
		}
		os.Exit(code)
	case !strings.HasPrefix(name, "qcrew.exe"):
		return
	case len(os.Args) > 1:
		switch os.Args[1] {
		case session.ServerCommand, session.HolderCommand, WatchdogCommand, "session":
			return
		case remote.BridgeCommand, "version":
			os.Exit(runRole(os.Args[1], os.Args[2:]))
		}
	}
	os.Exit(2) // anything else would run the tests again
}

var beforeQuote = regexp.MustCompile(`(\\*)"`)

// shellCommandLine is how OpenSSH for Windows starts the shell of the service with a command
// (contrib/win32/win32compat/w32-doexec.c and misc.c in PowerShell/openssh-portable).
func shellCommandLine(command string) (shell, line string) {
	system := filepath.Join(os.Getenv("SystemRoot"), "System32")
	if os.Getenv(envFarShell) == "cmd" {
		shell = filepath.Join(system, "cmd.exe")
		return shell, `"` + shell + `" /c "` + command + `"`
	}
	shell = filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe")
	return shell, `"` + shell + `" -c "` + beforeQuote.ReplaceAllString(command, `$1$1\"`) + `"`
}

// playSSHService runs command as the SSH service of the other machine, in a job that ends what it leaves
// behind.
func playSSHService(command string) (int, error) {
	home := os.Getenv(envFar)
	shell, line := shellCommandLine(command)
	cmd := exec.Command(shell)
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: line}
	cmd.Dir, cmd.Env = home, farEnv(home)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	switch os.Getenv(envFarFault) {
	case "cut":
		cmd.Stdin = io.LimitReader(os.Stdin, 20)
	case "damaged":
		cmd.Stdin = io.MultiReader(io.LimitReader(os.Stdin, 20), strings.NewReader("x"), os.Stdin)
	}
	job, err := newJob(windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(job)
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	_ = joinJob(job, cmd.Process.Pid) // fails if the shell has ended already
	err = cmd.Wait()
	var failed *exec.ExitError
	if err != nil && !errors.As(err, &failed) {
		return 0, err
	}
	return cmd.ProcessState.ExitCode(), nil
}

// farEnv is the environment of the user there, without anything of this account.
func farEnv(home string) []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(strings.ToUpper(kv), "=")
		switch name {
		case "HOME", "HOMEDRIVE", "HOMEPATH", "USERPROFILE", "LOCALAPPDATA", "APPDATA", "PSMODULEPATH":
			continue
		}
		if !strings.HasPrefix(name, "QCREW_") {
			env = append(env, kv)
		}
	}
	return append(env, "USERPROFILE="+home, "HOME="+home, "LOCALAPPDATA="+filepath.Join(home, "AppData", "Local"),
		"APPDATA="+filepath.Join(home, "AppData", "Roaming"))
}

// farWindows is another machine with Windows: a folder on this one.
type farWindows struct {
	here, there store.Layout
	program     string // where qcrew goes there
	added       int
}

func newFarWindows(t *testing.T, shell string) *farWindows {
	t.Helper()
	here := newHome(t)
	bin := shortDir(t)
	home := filepath.Join(shortDir(t), "Jörg O’Neil's & Söhne")
	local := filepath.Join(home, "AppData", "Local")
	if err := os.MkdirAll(local, 0o700); err != nil {
		t.Fatal(err)
	}
	f := &farWindows{here: here, there: store.Layout{Root: filepath.Join(home, ".qatlas", "crew")},
		program: filepath.Join(local, "Programs", "qcrew", "bin", "qcrew.exe")}
	offline(t, f.there)
	if err := os.WriteFile(filepath.Join(bin, "ssh.exe"), testProgram(t), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+";"+os.Getenv("PATH"))
	t.Setenv(envFar, home)
	t.Setenv(envFarShell, shell)
	t.Cleanup(func() { stopSessions(t, f.there) })
	return f
}

func testProgram(t *testing.T) []byte {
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

// offer names a qcrew to be installed instead of a release. What follows a program in its file is not
// read by Windows, so that version makes it another one.
func (f *farWindows) offer(t *testing.T, version string) []byte {
	t.Helper()
	program := append(testProgram(t), version...)
	file := filepath.Join(t.TempDir(), "offered.exe")
	if err := os.WriteFile(file, program, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv(setup.EnvProgram, file)
	return program
}

// add runs "qcrew machine add" with answers typed in its terminal and returns what it says, its error
// included.
func (f *farWindows) add(t *testing.T, answers string) string {
	t.Helper()
	terminal, typed, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer terminal.Close()
	if _, err := io.WriteString(typed, answers); err != nil {
		t.Fatal(err)
	}
	_ = typed.Close()
	f.added++
	var out bytes.Buffer
	m := &machines{layout: f.here, terminal: terminal, stdin: terminal, stdout: &out, stderr: &out}
	err = m.add([]string{"dev@example.com"}, machineFlags{name: strconv.Itoa(f.added), session: session.Default})
	if err != nil {
		fmt.Fprintf(&out, "error: %v", err)
	}
	return out.String()
}

// check wants program to be installed, nil for none, with nothing next to it but, if aside is set, the
// one before.
func (f *farWindows) check(t *testing.T, program []byte, aside bool) {
	t.Helper()
	got, err := os.ReadFile(f.program)
	if err != nil && (program != nil || !os.IsNotExist(err)) {
		t.Fatal(err)
	}
	if !bytes.Equal(got, program) {
		t.Fatalf("%d bytes are installed, not those of the program with %d", len(got), len(program))
	}
	entries, err := os.ReadDir(filepath.Dir(f.program))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != "qcrew.exe" && !(aside && strings.HasPrefix(e.Name(), "qcrew.exe.old")) {
			t.Error("left behind:", e.Name())
		}
	}
}

// command sends one to the machine, which add has saved as "2".
func (f *farWindows) command(t *testing.T) {
	t.Helper()
	ctl(t, "", 0, "--machine", "2", "space", "list")
	if conn, err := sshTo(f.here, "dev@example.com", "").Join(context.Background(), "other"); !errors.Is(err, remote.ErrNotRunning) {
		t.Errorf("joined a session that does not run: %v, %v", conn, err)
	}
}

func TestWindowsMachine(t *testing.T) {
	targetTimeout = deadline // PowerShell starts slowly on a busy machine
	t.Cleanup(func() { targetTimeout = 0 })
	for shell, fault := range map[string]string{"cmd": "cut", "powershell": "damaged"} {
		t.Run(shell, func(t *testing.T) { testWindowsMachine(t, newFarWindows(t, shell), fault) })
	}
}

func testWindowsMachine(t *testing.T, f *farWindows, fault string) {
	first := f.offer(t, "one")
	says(t, f.add(t, "n\n"), "Install qcrew", "at "+f.program, "nothing was installed", "not saved")
	f.check(t, nil, false)
	says(t, f.add(t, "y\n"), "Installed qcrew", "Saved machine")
	f.check(t, first, false)
	if _, err := os.Stat(filepath.Join(filepath.Dir(f.program), "..", "share", "doc", "qcrew", "LICENSE")); err != nil {
		t.Error(err)
	}

	// Nothing on the way changes a byte.
	settings, err := os.ReadFile(f.there.ConfigFile())
	if err != nil {
		t.Fatal(err)
	}
	settings = append(settings, "# Größe\r\n# \u20ac\n\r\n"...)
	if err := os.WriteFile(f.there.ConfigFile(), settings, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := sshTo(f.here, "dev@example.com", "").Settings(context.Background())
	if err != nil || !bytes.Equal(got, settings) {
		t.Errorf("settings %q, want %q, %v", got, settings, err)
	}

	// A program runs in the session, which holds qcrew.exe in use.
	tr := track(t)
	conn := connect(t, f.there, session.Default)
	launch := api.Launch{Command: []string{os.Args[0], "test-program", tr.addr}}
	if err := call(conn, api.MethodSpaceCreate, api.SpaceCreate{Launch: launch}, nil); err != nil {
		t.Fatal(err)
	}
	tr.waitLive(t, 1)
	server := serverPID(t, f.there, session.Default)

	second := f.offer(t, "two")
	t.Setenv(envFarFault, fault)
	says(t, f.add(t, "y\n"), "Update qcrew", "the checksum does not match", "not saved")
	f.check(t, first, false)
	t.Setenv(envFarFault, "")
	says(t, f.add(t, "y\ny\n"), "Update qcrew", `Session "default" restarted.`, "Saved machine")
	f.check(t, second, true)
	if serverPID(t, f.there, session.Default) == server {
		t.Error("the server was not restarted")
	}
	tr.waitBeats(t)
	tr.waitLive(t, 1)
	says(t, machine(t, 0, "status"), "reachable")
	f.command(t)

	// The first command, which is for another system, has left nothing.
	entries, err := os.ReadDir(os.Getenv(envFar))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			t.Error("left behind:", e.Name())
		}
	}
}
