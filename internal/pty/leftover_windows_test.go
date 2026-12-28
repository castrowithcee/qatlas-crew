//go:build windows

package pty

import (
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &windows.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP}
}

func TestLeftovers(t *testing.T) {
	term, err := Start(Options{
		Command: []string{"cmd", "/d", "/c", os.Args[0] + " -test.run=TestLeftoverHelper & pause"},
		Env:     []string{envHelper + "=launch"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = term.Kill() })
	out := readAll(term)
	line := regexp.MustCompile(`detached=(\d+)\.`)
	testutil.WaitFor(t, wait, "the detached process", func() bool { return line.MatchString(out.String()) })
	pid, _ := strconv.Atoi(line.FindStringSubmatch(out.String())[1])

	// The launcher has to end before its child counts as detached.
	var found []Leftover
	testutil.WaitFor(t, wait, "the detached process to be found", func() bool {
		others, err := term.Others()
		if err != nil {
			return false
		}
		var members []ProcessID
		for _, p := range others {
			members = append(members, p.ID)
		}
		found, err = Leftovers("s", map[string][]ProcessID{"p1": members})
		return err == nil && len(found) == 1 && found[0].ID.PID == pid
	})
	if p := found[0]; p.Pane != "p1" || p.Name != "detached-helper" || p.Memory == 0 || p.Started.IsZero() {
		t.Errorf("unexpected %+v", p)
	}
	if err := term.Kill(); err != nil {
		t.Fatal(err)
	}
	testutil.WaitFor(t, wait, "the detached process gone", func() bool { return !testutil.Alive(pid) })
}
