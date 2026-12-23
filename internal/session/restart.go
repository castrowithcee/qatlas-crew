package session

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// RestartRunning has the program at exe, usually a version that was just installed, replace the servers of all
// running sessions below l, which must be the data directory of this process. Their programs go on. It returns the
// names of the restarted sessions, and an error that says how to repeat what failed.
//
// It may itself run in a pane of such a session: the holder keeps it like any other program.
func RestartRunning(l store.Layout, exe string) (done []string, err error) {
	sessions, err := List(l)
	if err != nil {
		return nil, err
	}
	var failed []string
	for _, s := range sessions {
		if !s.Running {
			continue // the next attach starts a server of the new version
		}
		cmd := exec.Command(exe, "session", "restart", s.Name)
		cmd.WaitDelay = time.Second // nobody else is to hold the output, but do not depend on it
		if out, err := cmd.CombinedOutput(); err != nil {
			why := strings.TrimSpace(strings.TrimPrefix(string(out), "qcrew: "))
			if why == "" {
				why = err.Error()
			}
			failed = append(failed, fmt.Sprintf("Session %q was not restarted (%s), its programs go on. "+
				"Try again with 'qcrew session restart %s'", s.Name, why, s.Name))
			continue
		}
		done = append(done, s.Name)
	}
	if len(failed) > 0 {
		return done, errors.New(strings.Join(failed, ". "))
	}
	return done, nil
}
