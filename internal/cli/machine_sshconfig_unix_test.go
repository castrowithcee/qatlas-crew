//go:build !windows

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// Every call for a machine with a file of its own carries that file, and a file
// that is gone is the reason, without ssh being started.
func TestMachineWithItsOwnSSHConfig(t *testing.T) {
	here, _ := otherMachine(t)
	config := filepath.Join(t.TempDir(), "other ssh config")
	if err := os.WriteFile(config, []byte("Host build\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	machine(t, 0, "add", "build", "--name", "own", "--ssh-config", config, "--session", "work")
	machine(t, 0, "add", "build", "--name", "plain", "--session", "work")
	machine(t, 0, "status")
	machine(t, 0, "reconnect", "own")

	checkCallsCarry(t, config)
	checkSharedApart(t, here, config)

	if err := os.Remove(config); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(os.Getenv("FAR"), "calls"))
	says(t, machine(t, 1, "status", "own"), "cannot read the ssh config file", config)
	if after, _ := os.ReadFile(filepath.Join(os.Getenv("FAR"), "calls")); string(after) != string(before) {
		t.Errorf("ssh was started without its file:\n%s", after)
	}
}

func checkCallsCarry(t *testing.T, config string) {
	t.Helper()
	calls, err := os.ReadFile(filepath.Join(os.Getenv("FAR"), "calls"))
	if err != nil {
		t.Fatal(err)
	}
	with, without := 0, 0
	for _, line := range strings.Split(string(calls), "\n") {
		switch {
		case strings.HasPrefix(line, "-F "+config+" "):
			with++
		case strings.Contains(line, "-- build"):
			without++
		}
	}
	if with < 3 || without < 3 {
		t.Errorf("with the file %d, without %d:\n%s", with, without, calls)
	}
}

// checkSharedApart sees the saved file and a shared connection of its own for it.
func checkSharedApart(t *testing.T, here store.Layout, config string) {
	t.Helper()
	all, err := remote.Machines(here)
	if err != nil || len(all) != 2 || all[0].SSHConfig != config || all[1].SSHConfig != "" {
		t.Fatal(all, err)
	}
	sockets := [2]string{}
	for i, one := range all {
		s := sshTo(here, one.Target, one.SSHConfig)
		command, _, err := s.Login(false)
		if err != nil {
			t.Fatal(err)
		}
		for j, a := range command {
			if a == "-S" {
				sockets[i] = command[j+1]
			}
		}
	}
	if sockets[0] == "" || sockets[0] == sockets[1] {
		t.Errorf("shared connections %q", sockets)
	}
}

func TestParseRemoteWithAnSSHConfig(t *testing.T) {
	_, file, _, _, err := parseRemote([]string{"--remote", "h", "--ssh-config", "conf"})
	if abs, _ := filepath.Abs("conf"); err != nil || file != abs {
		t.Fatal(file, err)
	}
	if _, _, _, _, err := parseRemote([]string{"--ssh-config", "conf"}); err == nil {
		t.Error("taken without --remote")
	}
}
