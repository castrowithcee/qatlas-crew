//go:build linux || darwin

package server

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

func init() { systemPrograms["screen"] = playScreen }

// playScreen has the alternate screen until it reads a line.
func playScreen() error {
	fmt.Print(altScreen + "screen up.")
	_, err := bufio.NewReader(os.Stdin).ReadString('\n')
	fmt.Print(mainScreen)
	return err
}

// realPrograms makes this test binary the program "screen" for everything that a
// pane starts, without variables of the pane.
func realPrograms(t *testing.T) (tr *tracker, exe string) {
	t.Helper()
	quietShell(t)
	tr = track(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(envTracker, tr.addr)
	t.Setenv(envProgram, "screen")
	return tr, exe
}

func TestRealFullScreenProgramRunsAgain(t *testing.T) {
	for _, typed := range []bool{true, false} {
		tr, exe := realPrograms(t)
		dir := t.TempDir()
		s := startSaved(t, pty.Native{}, dir, time.Hour)
		c, _ := s.attach(300, 24)
		var pane = c.space(api.Launch{Command: map[bool][]string{false: {exe, "a 'b'"}}[typed], Dir: t.TempDir()}).Pane
		if typed {
			c.typeText(pane, "'"+exe+"' \"a 'b'\"\r")
		}
		for n := range 3 {
			c.waitScreen(pane, "screen up.")
			s.waitProgram(pane, exe, "a 'b'")
			tr.waitLive(t, 1)
			tr.wantSeen(t, n+1)
			s.stop()
			tr.waitLive(t, 0)
			s = startSaved(t, pty.Native{}, dir, time.Hour)
			c, _ = s.attach(300, 24)
		}
		c.waitScreen(pane, "screen up.")
		c.typeText(pane, "\r")
		tr.waitLive(t, 0)
		c.typeText(pane, "echo still' 'here\r")
		c.waitScreen(pane, "still here")
		s.stop()
	}
}

func TestRealScriptIsNotStartedAgain(t *testing.T) {
	tr, exe := realPrograms(t)
	folder, dir := t.TempDir(), t.TempDir()
	runs := filepath.Join(folder, "runs")
	script := filepath.Join(folder, "deploy.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho \"ran $*\" >>'"+runs+"'\n'"+exe+"'\n:\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	s := startSaved(t, pty.Native{}, dir, time.Hour)
	c, _ := s.attach(300, 24)
	pane := c.space(api.Launch{Command: []string{script, "one"}, Dir: folder}).Pane
	c.waitScreen(pane, "screen up.")
	s.lookNow(pane, true)
	if program, _ := s.pane(pane).programNow(); program != nil {
		t.Errorf("%q counts as a full screen program", program)
	}
	s.stop()
	tr.waitLive(t, 0)

	s = startSaved(t, pty.Native{}, dir, time.Hour)
	c, _ = s.attach(300, 24)
	c.waitScreen(pane, "deploy.sh one")
	c.typeText(pane, " two\r")
	c.waitScreen(pane, "screen up.")
	got, err := os.ReadFile(runs)
	if want := "ran one\nran one two\n"; err != nil || string(got) != want {
		t.Errorf("the script notes %q, %v, want %q", got, err, want)
	}
	c.typeText(pane, "\r")
	tr.waitLive(t, 0)

	// Typed, and with the program behind a pipe, it is forgotten.
	for _, line := range []string{strings.TrimSpace("'" + script + "' three"), "sleep 305 | '" + exe + "'"} {
		c.typeText(pane, line+"\r")
		tr.waitLive(t, 1)
		s.lookNow(pane, true)
		if program, _ := s.pane(pane).programNow(); program != nil {
			t.Errorf("%s: %q counts as a full screen program", line, program)
		}
		c.typeText(pane, "\x03")
		tr.waitLive(t, 0)
	}
}
