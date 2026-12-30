package doctor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/session"
)

// envFake names a folder. With it the test program stands in for ssh, and the target says what it does.
const envFake = "QCREW_TEST_DOCTOR_SSH"

func TestMain(m *testing.M) {
	if dir := os.Getenv(envFake); dir != "" {
		target := os.Args[len(os.Args)-2]
		if slices.Contains(os.Args, "LogLevel=DEBUG2") {
			os.Exit(fakeKex(dir, target))
		}
		os.Exit(fakeSSH(dir, target))
	}
	os.Exit(m.Run())
}

func fakeSSH(dir, target string) int {
	kind, _, _ := strings.Cut(target, ".")
	switch kind {
	case "auth":
		fmt.Fprintln(os.Stderr, "Permission denied (publickey).")
		return 255
	case "down":
		fmt.Fprintln(os.Stderr, "Connection refused")
		return 255
	case "changed":
		fmt.Fprintln(os.Stderr, "REMOTE HOST IDENTIFICATION HAS CHANGED!")
		return 255
	case "hang", "child":
		// The lock is held as long as this process lives.
		if _, ok, err := session.TryLock(filepath.Join(dir, target)); !ok || err != nil {
			return 1
		}
		if kind == "hang" && runtime.GOOS != "windows" { // such as a proxy command
			child := exec.Command(os.Args[0], "child."+target, "exit")
			child.Stdout, child.Stderr = os.Stdout, os.Stderr
			if child.Start() != nil {
				return 1
			}
		}
		time.Sleep(time.Minute)
		return 1
	}
	answer := "os=Linux\narch=x86_64\nsum=ok\nstate=managed\npath=/home/x/.local/bin/qcrew\n"
	switch kind {
	case "none":
		answer = "os=Linux\narch=x86_64\nsum=ok\nstate=none\npath=/home/x/.local/bin/qcrew\n"
	case "odd":
		answer = "os=Plan9\n"
	case "old":
		answer += "version=qcrew v1.1.0\n"
	default:
		answer += "version=qcrew v1.2.0\n"
	}
	fmt.Print("qcrew-remote-ready:1\n" + answer)
	return 0
}

// machine is the finding about qcrew on the only machine.
func machine(t *testing.T, d Deps, severity kit.Severity) kit.Finding {
	t.Helper()
	fs := run(t, d, "machines")
	if len(fs) != 2 || fs[0].Severity != severity {
		t.Fatalf("want %s and one about the key exchange, got %+v", severity, fs)
	}
	f := fs[0]
	switch {
	case severity == kit.SeverityUnchecked && f.Reason == "":
		t.Error("no reason")
	case severity != kit.SeverityOK && severity != kit.SeverityUnchecked && (f.Cause == "" || f.NextStep == ""):
		t.Errorf("cause or next step missing: %+v", f)
	}
	return f
}

// machineDeps saves a machine for each target and reaches them with the fake.
func machineDeps(t *testing.T, targets ...string) (Deps, string) {
	t.Helper()
	dir, bin := t.TempDir(), t.TempDir()
	t.Setenv(envFake, dir)
	d := testDeps(t)
	write(t, filepath.Join(bin, program("ssh")), "", 0o700)
	d.Environ = []string{"PATH=" + bin}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var all []remote.Machine
	for i, target := range targets {
		all = append(all, remote.Machine{ID: fmt.Sprintf("%08d%024d", i, 0), Name: target, Target: target, Enabled: true})
	}
	d.Machines = func() ([]remote.Machine, error) { return all, nil }
	d.SSH = func(m remote.Machine) remote.SSH {
		return remote.SSH{Target: m.Target, Layout: d.Layout, Program: self, ReadOnly: true}
	}
	return d, dir
}

func TestMachines(t *testing.T) {
	for target, want := range map[string]kit.Severity{
		"ok.example": kit.SeverityOK, "old.example": kit.SeverityWarning, "none.example": kit.SeverityWarning,
		"auth.example": kit.SeverityWarning, "down.example": kit.SeverityError, "changed.example": kit.SeverityError,
		"odd.example": kit.SeverityUnchecked,
	} {
		d, _ := machineDeps(t, target)
		f := machine(t, d, want)
		if f.Repair != nil {
			t.Errorf("%s: nothing is repaired on other machines", target)
		}
		if _, err := os.Stat(d.Layout.Root); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s: asking made the data folder", target)
		}
	}
	d, _ := machineDeps(t)
	one(t, d, "machines", kit.SeverityOK)
	d.Machines = func() ([]remote.Machine, error) { return nil, errors.New("broken") }
	one(t, d, "machines", kit.SeverityUnchecked)
}

func TestHangingMachinesEndInTime(t *testing.T) {
	if sum := sessionTimeout + terminalTimeout + 3*tmuxTimeout + leftoverTimeout + machineTimeout + grace; sum >= 30*time.Second {
		t.Fatalf("the default limits add up to %s", sum)
	}
	targets := []string{"hang.a", "hang.b", "hang.c"}
	d, dir := machineDeps(t, targets...)
	d.MachineTimeout = 2 * time.Second
	r, err := New(d)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	report, err := r.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > d.MachineTimeout+grace {
		t.Errorf("took %s", took)
	}
	for _, f := range report.Findings {
		if f.Area == AreaMachines && !strings.HasSuffix(f.ID, "-kex") && (f.Severity != kit.SeverityError || f.Cause != "it cannot be reached") {
			t.Errorf("%+v", f)
		}
	}
	if runtime.GOOS != "windows" {
		for _, target := range targets {
			targets = append(targets, "child."+target)
		}
	}
	for _, target := range []string{"hang.a", "hang.b", "hang.c"} {
		targets = append(targets, "kex."+target)
	}
	for _, target := range targets {
		assertGone(t, filepath.Join(dir, target))
	}
}

// assertGone waits for the end of the process that held the lock at path.
func assertGone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("it never ran: %v", err)
	}
	release, ok, err := session.TryLock(path)
	for end := time.Now().Add(5 * time.Second); !ok && err == nil && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond) // a killed process takes a moment
		release, ok, err = session.TryLock(path)
	}
	if !ok || err != nil {
		t.Fatalf("%s still runs: %v", path, err)
	}
	release()
}
