//go:build !windows

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/remote/setup"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// farShell has the shells on the other machine greet.
func farShell(t *testing.T, there store.Layout, greeting string) {
	t.Helper()
	shell := filepath.Join(filepath.Dir(there.Root), "shell")
	if err := os.WriteFile(shell, []byte("#!/bin/sh\necho "+greeting+"\nexec /bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	config, err := os.ReadFile(there.ConfigFile())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(there.ConfigFile(), []byte(string(config)+"default_shell: "+shell+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A machine without qcrew that asks for a password is added, set up and used
// without a command.
func TestAddMachineInTheUserInterface(t *testing.T) {
	here, there := otherMachine(t)
	far := os.Getenv("FAR")
	program := ownProgram(t, "one")
	farShell(t, there, "far-shell-is-up")
	if err := os.Mkdir(filepath.Join(far, "zebra"), 0o700); err != nil {
		t.Fatal(err)
	}

	var env []string
	for _, name := range []string{"FAR", "FAKE_BIN", setup.EnvProgram} {
		env = append(env, name+"="+os.Getenv(name))
	}
	term, _ := atTerminal(t, env...)
	send(t, term, "\x02settings\r")
	expect(t, term, "Settings")
	send(t, term, strings.Repeat("\t", 6))
	expect(t, term, "+ Add machine")
	send(t, term, "\r")
	expect(t, term, "Address as you type it")
	send(t, term, "bare-locked.example.com\r")
	expect(t, term, "never sees or keeps it")
	send(t, term, "\r")
	expect(t, term, "Password:")
	if len(installed(t)) != 0 {
		t.Error("installed before a login")
	}
	send(t, term, "secret\r")
	expect(t, term, "qcrew is missing there")
	if installed(t) != "" {
		t.Error("installed without consent")
	}
	send(t, term, "\t\r")
	expect(t, term, "is connected")
	if installed(t) != string(program) {
		t.Error("not installed")
	}
	all, err := remote.Machines(here)
	if err != nil || len(all) != 1 || all[0].Target != "bare-locked.example.com" {
		t.Fatalf("saved %v, %v", all, err)
	}

	send(t, term, "\x02new space\r")
	expect(t, term, "On machine")
	send(t, term, "\t")
	expect(t, term, "zebra")
	send(t, term, "\r")
	expect(t, term, "far-shell-is-up")
	send(t, term, "echo at:$HOME:\r")
	expect(t, term, "at:"+far+":")
	send(t, term, detachKeys)
	expect(t, term, "code 0")
	qcrew(t, 0, "stop")
}
