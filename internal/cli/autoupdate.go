package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/charmbracelet/x/term"

	"github.com/castrowithcee/qatlas-crew/internal/config"
	"github.com/castrowithcee/qatlas-crew/internal/release"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const (
	// The start waits this long at most for the look and for the download with the trial of the new program.
	startLook    = 5 * time.Second
	startInstall = 90 * time.Second
	// startLookAge is shorter than lookAge, so that a start soon takes a new release.
	startLookAge = time.Hour
	// retryAfter keeps an update that fails, or whose program still finds itself outdated, from running at every start.
	retryAfter = 24 * time.Hour

	autoFormat = 1
	autoFile   = "autoupdate.json"
	autoLock   = "autoupdate.lock"
)

// autoAttempt is the last version that was installed by itself, or tried to be.
type autoAttempt struct {
	Version string    `json:"version"`
	At      time.Time `json:"at"`
}

// autoUpdate installs a new version before a session is opened.
type autoUpdate struct {
	dir         string // of the record and the lock
	now         func() time.Time
	newer       func() string
	installable func() error
	install     func(ctx context.Context, version string) (installed bool, err error)
}

// run reports whether the new program is in place, and what the user has to be told. Where the program cannot replace
// itself, the window offers the version as without automatic updates.
func (a autoUpdate) run(stdout io.Writer) (installed bool, note string) {
	version := a.newer()
	if version == "" || a.installable() != nil || os.MkdirAll(a.dir, 0o700) != nil {
		return false, ""
	}
	// Another start that is updating is not waited for.
	unlock, ok, err := session.TryLock(filepath.Join(a.dir, autoLock))
	if err != nil || !ok {
		return false, ""
	}
	defer unlock()
	if !a.claim(version) {
		return false, ""
	}
	fmt.Fprintf(stdout, "Updating qcrew to %s. ctrl+c skips it.\n", version)
	ctx, cancel := context.WithTimeout(context.Background(), startInstall)
	defer cancel()
	installed, err = a.install(ctx, version)
	if err != nil {
		note = fmt.Sprintf("Updating to %s failed: %v", version, err)
		fmt.Fprintf(stdout, "qcrew: %s\n", note)
	}
	return installed, note
}

// claim notes before the attempt that version is being installed. It is false if that was done a short while ago, or
// cannot be remembered.
func (a autoUpdate) claim(version string) bool {
	file := filepath.Join(a.dir, autoFile)
	var last autoAttempt
	if store.ReadState(file, autoFormat, &last) == nil && last.Version == version {
		if age := a.now().Sub(last.At); age >= 0 && age < retryAfter {
			return false
		}
	}
	return store.WriteState(file, autoFormat, autoAttempt{Version: version, At: a.now()}) == nil
}

// updateAtStart installs a new version before the session s is opened in this terminal, if the settings say so. done
// means that the new program, run with args, has taken over and ended with err. Otherwise the session opens with this
// program, and note says why if an update failed. Only a start that opens a session calls it.
func updateAtStart(s *session.Session, args []string, stdout io.Writer) (done bool, note string, err error) {
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) || refuseNested(s) != nil {
		return false, "", nil
	}
	settings, _, err := config.Open(s.ConfigFile())
	if err != nil || !settings.Config().AutoUpdates() {
		return false, "", nil // the client says what is wrong with the settings
	}
	layout, err := store.Home()
	if err != nil {
		return false, "", nil // as is this
	}
	release.CleanUp()
	up, err := release.New()
	if err != nil {
		return false, "", nil // a development build
	}
	lk := newLooker(layout, settings.Config, startLook)
	lk.age = startLookAge
	installed, note := autoUpdate{
		dir: layout.Cache(), now: time.Now, newer: lk.newer, installable: up.Installable,
		install: func(ctx context.Context, version string) (bool, error) {
			installed, _, err := installAndRestart(ctx, up, version, downloadProgress(stdout, version))
			return installed, err
		},
	}.run(stdout)
	if !installed {
		return false, note, nil
	}
	err = takeOver(up.Program(), args...)
	var status exitStatus
	if err == nil || errors.As(err, &status) {
		return true, "", err
	}
	return false, fmt.Sprintf("A new version is installed, but did not take over (%v). Run qcrew again.", err), nil
}
