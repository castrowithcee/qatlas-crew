package ui

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/remote"
)

// foundSSH replaces the search for installed programs.
func foundSSH(t *testing.T, programs ...remote.Program) {
	t.Helper()
	before := findPrograms
	findPrograms = func(context.Context) []remote.Program { return programs }
	t.Cleanup(func() { findPrograms = before })
}

func TestSettingsChooseSSH(t *testing.T) {
	foundSSH(t,
		remote.Program{Path: `C:\Windows\System32\OpenSSH\ssh.exe`, Version: "OpenSSH_for_Windows_9.5p1", Note: "Built into Windows"},
		remote.Program{Path: `C:\Program Files\Git\usr\bin\ssh.exe`, Version: "OpenSSH_10.2p1",
			Note: "Git for Windows. It cannot use the SSH agent service of Windows"})
	for name, size := range map[string][2]int{"wide": {120, 36}, "narrow": {52, 30}} {
		t.Run(name, func(t *testing.T) {
			f, _ := startSettings(t, size[0], size[1], "format: 1\n")
			f.model.openSettings()
			f.settle()
			f.model.openSSHPick(f.page())
			f.settle()
			f.shows(true, "ssh from PATH", "OpenSSH_10.2p1")
			f.snapshot("sshpick-" + name)
		})
	}
}

// ownSSH is a program that can be chosen.
func ownSSH(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "my ssh")
	if err := os.WriteFile(path, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSettingsChooseFoundSSH(t *testing.T) {
	program := ownSSH(t)
	foundSSH(t, remote.Program{Path: program, Version: "OpenSSH_10.2p1"})
	f, _ := startSettings(t, 120, 36, "format: 1\n")
	f.model.openSettings()
	f.settle()
	p := f.page()
	f.model.openSSHPick(p)
	f.settle()
	f.send(keys("down")...)
	f.send(keys("enter")...)
	f.settle()
	if f.page() != p || p.file.Value(sshProgramKey) != program {
		t.Errorf("chosen %q", p.file.Value(sshProgramKey))
	}
	f.model.openSSHPick(p) // and back to that of PATH
	f.settle()
	f.send(keys("up")...)
	f.send(keys("enter")...)
	f.settle()
	if got := p.file.Value(sshProgramKey); got != "" {
		t.Errorf("chosen %q", got)
	}
}

func TestSettingsTypeSSHPath(t *testing.T) {
	foundSSH(t)
	program := ownSSH(t)
	f, _ := startSettings(t, 120, 36, "format: 1\n")
	f.model.openSettings()
	f.settle()
	f.model.openSSHPick(f.page())
	f.settle()
	f.typeText(filepath.ToSlash(filepath.Dir(program)) + "/my")
	f.send(keys("enter")...)
	f.settle()
	if got := f.page().file.Value(sshProgramKey); got != program {
		t.Errorf("chosen %q, want %q", got, program)
	}
}
