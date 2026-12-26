package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/doctor"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// fakeSetup is a setup below dir with one server that is older than this program. Renewing it writes the file
// "renewed", or fails if broken is set. Nothing of the real home, its sessions or its ssh is looked at.
func fakeSetup(dir string, broken bool) doctor.Deps {
	renewed := filepath.Join(dir, "renewed")
	return doctor.Deps{
		Layout: store.Layout{Root: filepath.Join(dir, "crew")}, GOOS: runtime.GOOS, Version: "v1.2.0",
		Sessions: func(context.Context) ([]doctor.Server, error) {
			version := "v1.1.0"
			if _, err := os.Stat(renewed); err == nil {
				version = "v1.2.0"
			}
			return []doctor.Server{{Session: "work", State: doctor.ServerRunning, Version: version}}, nil
		},
		Renew: func(string) error {
			if broken {
				return errors.New("the server did not start")
			}
			return os.WriteFile(renewed, nil, 0o600)
		},
		Tmux:      func(context.Context, ...string) (string, error) { return "", errors.New("no tmux") },
		FreeSpace: func(string) (uint64, error) { return 1 << 40, nil },
		Machines:  func() ([]remote.Machine, error) { return nil, nil },
		SSH:       func(remote.Machine) remote.SSH { return remote.SSH{} },
	}
}

// fakeDoctor makes "qcrew doctor" look at a fakeSetup whose git and ssh are missing unless withTools is set.
func fakeDoctor(t *testing.T, broken, withTools bool) string {
	t.Helper()
	dir := t.TempDir()
	d := fakeSetup(dir, broken)
	if withTools {
		bin := filepath.Join(dir, "bin")
		if err := os.MkdirAll(bin, 0o700); err != nil {
			t.Fatal(err)
		}
		ext := ""
		if runtime.GOOS == "windows" {
			ext = ".exe"
		}
		for _, name := range []string{"git" + ext, "ssh" + ext} {
			if err := os.WriteFile(filepath.Join(bin, name), nil, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		d.Environ = []string{"PATH=" + bin, "HOME=" + dir, "USERPROFILE=" + dir}
	}
	old := doctorDeps
	doctorDeps = func() (doctor.Deps, error) { return d, nil }
	t.Cleanup(func() { doctorDeps = old })
	return dir
}

func renewedIn(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "renewed"))
	return err == nil
}

// listing lists what is below dir.
func listing(t *testing.T, dir string) string {
	t.Helper()
	var all []string
	err := filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		all = append(all, path+" "+info.Mode().String())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(all, "\n")
}

func findings(t *testing.T, out string) map[string]map[string]any {
	t.Helper()
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		var wrapped map[string][]map[string]any
		if err := json.Unmarshal([]byte(out), &wrapped); err != nil {
			t.Fatalf("stdout is not only JSON: %v: %s", err, out)
		}
		for _, v := range wrapped {
			rows = v
		}
	}
	got := map[string]map[string]any{}
	for _, r := range rows {
		got[r["subject"].(string)] = r
	}
	return got
}

func TestDoctorWithoutTerminalOnlyReports(t *testing.T) {
	dir := fakeDoctor(t, false, true)
	before := listing(t, dir)
	out, errs := ctl(t, "y\n", 0, "doctor")
	if !strings.Contains(out, "session work") || !strings.Contains(out, "qcrew session restart work") {
		t.Errorf("report: %s", out)
	}
	if strings.Contains(errs, "Repairs:") || listing(t, dir) != before {
		t.Errorf("it did more than report: %s", errs)
	}
}

func TestDoctorConfirmRepairs(t *testing.T) {
	dir := fakeDoctor(t, false, true)
	out, errs := ctl(t, "", 0, "doctor", "--confirm", "--output", "json")
	if !renewedIn(dir) {
		t.Fatalf("not repaired: %s", errs)
	}
	if got := findings(t, out)["session work"]; got["severity"] != "ok" {
		t.Errorf("after the repair: %v", got)
	}
}

func TestDoctorReportsAsJSON(t *testing.T) {
	dir := fakeDoctor(t, false, true)
	out, _ := ctl(t, "", 0, "doctor", "--output", "json")
	got := findings(t, out)["session work"]
	if got["severity"] != "warning" || got["cause"] == nil || got["next_step"] == nil || got["repair"] == nil {
		t.Errorf("finding: %v", got)
	}
	if renewedIn(dir) {
		t.Error("repaired without consent")
	}
}

func TestDoctorFailedRepair(t *testing.T) {
	dir := fakeDoctor(t, true, true)
	out, errs := ctl(t, "", 0, "doctor", "--confirm") // a warning remains, not an error
	if renewedIn(dir) || !strings.Contains(errs, "Failed:") || !strings.Contains(out+errs, "did not start") {
		t.Errorf("out %s\nerr %s", out, errs)
	}
}

func TestDoctorExitsWith3OnErrors(t *testing.T) {
	fakeDoctor(t, false, false)
	d, _ := doctorDeps()
	d.Environ = []string{"PATH=" + t.TempDir()}
	doctorDeps = func() (doctor.Deps, error) { return d, nil }
	if out, _ := ctl(t, "", 3, "doctor"); !strings.Contains(out, "git is not in PATH") {
		t.Errorf("report: %s", out)
	}
}

func TestDoctorReportIsReadable(t *testing.T) {
	fakeDoctor(t, false, true)
	out, _ := ctl(t, "", 0, "doctor")
	for _, want := range []string{"Version\n", "  warning      session work [server.s", "  not checked  colors\n",
		"               Run 'qcrew session restart work', which keeps the programs.\n", "\n0 errors, 1 warning, "} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
}

func TestDoctorWrapsLongTexts(t *testing.T) {
	table := &doctorTable{paths: []string{"/home/some body/.qatlas/crew"}}
	text := "Make /home/some body/.qatlas/crew/config.yaml readable, then run 'qcrew config check' and look " +
		strings.Repeat("again and ", 20) + "again."
	lines := table.wrap(text, 30)
	for _, line := range lines {
		if len(line) > 30 && strings.Contains(line, " again") {
			t.Errorf("too wide: %q", line)
		}
	}
	joined := strings.Join(lines, "\n")
	for _, whole := range []string{"/home/some body/.qatlas/crew/config.yaml", "'qcrew config check'"} {
		if !strings.Contains(joined, whole) {
			t.Errorf("%q is broken in:\n%s", whole, joined)
		}
	}
	if strings.Join(lines, " ") != text {
		t.Errorf("text changed:\n%s", joined)
	}
}

func TestDoctorRefusesMachine(t *testing.T) {
	fakeDoctor(t, false, true)
	if _, errs := ctl(t, "", 2, "doctor", "--machine", "build"); !strings.Contains(errs, "leave out --machine") {
		t.Error(errs)
	}
}
