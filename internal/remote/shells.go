// Which shell a target has is found out as in herdr (src/remote/attach.rs, Apache-2.0), see
// THIRD_PARTY_NOTICES.md.

package remote

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// commandLine is what ssh hands to the shell of the target: for Linux and macOS, and for Windows. There
// the shell can be cmd.exe or PowerShell.
type commandLine struct{ posix, windows string }

// understood runs try with the command line for the kind of target, and once more with the other one if
// the target did not understand the first. That one has then started nothing. Which kind it is gets
// noted, so that each further command needs a single attempt.
func (s SSH) understood(c commandLine, try func(line string) error) error {
	lines := []string{c.posix, c.windows}
	windows := s.isWindows()
	if windows {
		lines = []string{c.windows, c.posix}
	}
	err := try(lines[0])
	if !notUnderstood(err, windows) {
		return err
	}
	other := try(lines[1])
	if notUnderstood(other, !windows) {
		return err
	}
	s.noteWindows(!windows)
	return other
}

// notUnderstood says that the shell of the target did not know the program that runs the command: there is
// no /bin/sh on Windows and no powershell.exe elsewhere. The words of a shell depend on its language, so
// what counts is that neither the marker nor a status of the command itself came.
func notUnderstood(err error, windows bool) bool {
	var e *Error
	return errors.As(err, &e) && e.mute && (e.Kind == ErrFailed || windows && e.Kind == ErrNotInstalled)
}

// windowsNote is an empty file that exists if the target runs Windows. A hash, as a target can hold
// anything.
func (s SSH) windowsNote() string {
	sum := sha256.Sum256([]byte(s.identity()))
	return filepath.Join(s.Layout.Cache(), "remote-windows", hex.EncodeToString(sum[:16]))
}

func (s SSH) isWindows() bool {
	_, err := os.Stat(s.windowsNote())
	return err == nil
}

// noteWindows may fail: the next command then tries both again.
func (s SSH) noteWindows(yes bool) {
	if s.ReadOnly {
		return
	}
	if !yes {
		_ = os.Remove(s.windowsNote())
		return
	}
	if os.MkdirAll(filepath.Dir(s.windowsNote()), 0o700) == nil {
		_ = os.WriteFile(s.windowsNote(), nil, 0o600)
	}
}

// statusMarker starts the line of stderr in which a script on Windows tells its status: PowerShell as the
// shell of the SSH service replaces every status by 1.
const statusMarker = "qcrew-remote-status:"

// ownStatus takes that line out of stderr.
func ownStatus(stderr string) (rest string, status int, ok bool) {
	before, after, ok := strings.Cut(stderr, "\n"+statusMarker)
	number, after, _ := strings.Cut(after, "\n")
	status, err := strconv.Atoi(strings.TrimSpace(number))
	if !ok || err != nil {
		return stderr, 0, false
	}
	if status <= 0 || status >= exitSSH { // those mean something else
		status = 1
	}
	return before + "\n" + after, status, true
}

// posixLine runs script on the target with /bin/sh, whatever the login shell is,
// and also finds programs where the installer of qcrew puts them.
func posixLine(script string) string {
	return "/bin/sh -c " + quote(`PATH="$PATH:$HOME/.local/bin"; export PATH; `+script)
}

// answering is posixLine for a script that writes the marker first.
func answering(script string) string {
	return posixLine(`printf '\n%s\n' ` + readyMarker + "\n" + script)
}

// qcrewLine runs qcrew on the target. args must be plain words.
func qcrewLine(args string) commandLine {
	return commandLine{answering("exec qcrew " + args), powershell(sayReady + startQcrew(args))}
}
