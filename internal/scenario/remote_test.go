package scenario

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// sshTo puts a program into the PATH of m that stands in for ssh and runs every command as the user of far.
func (m *machine) sshTo(far *machine) {
	m.t.Helper()
	var script strings.Builder
	script.WriteString("#!/bin/sh\nfor line; do :; done\nunset $(env | sed -n 's/^\\(QCREW[A-Z_]*\\)=.*/\\1/p')\n")
	for _, kv := range far.env {
		if strings.HasPrefix(kv, "QCREW_") || strings.HasPrefix(kv, "HOME=") {
			fmt.Fprintf(&script, "export '%s'\n", kv)
		}
	}
	fmt.Fprintf(&script, "PATH='%s':/usr/bin:/bin\nexec /bin/sh -c \"$line\"\n", filepath.Dir(far.program()))
	m.write("ssh/ssh", []byte(script.String()))
	m.env = append(m.env, "PATH="+filepath.Join(m.root, "ssh")+":"+os.Getenv("PATH"))
}

// Connecting to another machine replaces its server if a newer qcrew is installed there. A program in it goes on.
func TestConnectingReplacesAnOlderServer(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for ssh is a shell script")
	}
	before, after := updateProgram(t, oldVersion), updateProgram(t, newVersion)
	far, here := newMachine(t, before), newMachine(t, after)
	here.sshTo(far)
	for _, m := range []*machine{far, here} {
		m.startServer()
		t.Cleanup(func() {
			if t.Failed() {
				log, _ := os.ReadFile(filepath.Join(m.root, "crew", "logs", "default.log"))
				t.Logf("log:\n%s", log)
				m.qcrew(0, "session", "stop")
			}
		})
	}
	far.write("seen-in-files", nil)
	far.pane = far.openPane("test-tick", filepath.Join(far.root, "tick"))
	testutil.WaitFor(t, deadline, "the program", func() bool { far.tickPID, _ = far.ticks(); return far.tickPID != 0 })
	far.pids = append(far.pids, far.tickPID)
	far.wantProgramGoesOn("before")
	server, _, _ := far.serverNow()

	far.write("prefix/bin/new", after) // a file that runs cannot be written
	if err := os.Rename(filepath.Join(far.root, "prefix", "bin", "new"), far.program()); err != nil {
		t.Fatal(err)
	}
	done := filepath.Join(here.root, "done")
	pane := here.openPane("test-run", done, here.program(), "--remote", "dev@example.com")
	shows := func(regex string) {
		t.Helper()
		here.qcrew(0, "pane", "wait", pane, "--regex", regex, "--timeout", deadline.String())
	}
	shows("Updated the")
	far.wantServer(newVersion, server)
	far.wantProgramGoesOn("after")

	here.qcrew(0, "pane", "keys", pane, "ctrl+b", "a") // to Files, as there is no repository for Overview
	shows("seen-in-files")
	here.qcrew(0, "pane", "keys", pane, "ctrl+b", "q")
	testutil.WaitFor(t, deadline, "the end of the client", func() bool {
		b, _ := os.ReadFile(done)
		return strings.TrimSpace(string(b)) == "0"
	})
	here.serverNow()
	for _, m := range []*machine{far, here} {
		m.qcrew(0, "session", "stop")
		for _, pid := range m.pids {
			testutil.WaitFor(t, deadline, fmt.Sprintf("the end of process %d", pid), func() bool { return !testutil.Alive(pid) })
		}
	}
}

// Connecting to a saved machine with an older qcrew updates it, with automatic updates on. A program there goes on.
func TestConnectingUpdatesASavedMachine(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for ssh is a shell script")
	}
	before, after := updateProgram(t, oldVersion), updateProgram(t, newVersion)
	far, here := newMachine(t, before), newMachine(t, after)
	here.sshTo(far)
	here.write("new", after)
	if err := os.Chmod(filepath.Join(here.root, "new"), 0o755); err != nil {
		t.Fatal(err)
	}
	here.env = append(here.env, "QCREW_REMOTE_BINARY="+filepath.Join(here.root, "new"))
	settings, err := os.ReadFile(filepath.Join(here.root, "crew", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	here.write("crew/config.yaml", append(settings, "update_auto: true\n"...))
	for _, m := range []*machine{far, here} {
		m.startServer()
		t.Cleanup(func() {
			if t.Failed() {
				for _, p := range []string{"logs/default.log", "state/machines.json"} {
					b, _ := os.ReadFile(filepath.Join(m.root, "crew", p))
					t.Logf("%s:\n%s", p, b)
				}
				m.qcrew(0, "session", "stop")
			}
		})
	}
	far.pane = far.openPane("test-tick", filepath.Join(far.root, "tick"))
	testutil.WaitFor(t, deadline, "the program", func() bool { far.tickPID, _ = far.ticks(); return far.tickPID != 0 })
	far.pids = append(far.pids, far.tickPID)
	far.wantProgramGoesOn("before")
	server, _, _ := far.serverNow()

	here.qcrew(0, "machine", "add", "dev@example.com", "--name", "far")
	done := filepath.Join(here.root, "done")
	pane := here.openPane("test-run", done, here.program(), "session", "attach", "ui")
	t.Cleanup(func() {
		if t.Failed() {
			t.Log(here.qcrew(0, "pane", "read", pane))
		}
	})
	here.qcrew(0, "pane", "wait", pane, "--regex", "Updated the", "--timeout", "30s")
	far.wantServer(newVersion, server)
	far.wantProgramGoesOn("after")

	here.qcrew(0, "pane", "keys", pane, "ctrl+b", "q")
	testutil.WaitFor(t, deadline, "the end of the client", func() bool {
		b, _ := os.ReadFile(done)
		return strings.TrimSpace(string(b)) == "0"
	})
	here.qcrew(0, "session", "stop", "ui")
	for _, m := range []*machine{far, here} {
		m.qcrew(0, "session", "stop")
		for _, pid := range m.pids {
			testutil.WaitFor(t, deadline, fmt.Sprintf("the end of process %d", pid), func() bool { return !testutil.Alive(pid) })
		}
	}
}
