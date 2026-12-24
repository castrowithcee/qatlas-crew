// The detection, the transfer and the replacement follow herdr
// (src/remote/attach.rs, Apache-2.0), see THIRD_PARTY_NOTICES.md.

package remote

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/session"
)

// maxPath bounds a path that the target names.
const maxPath = 1024

// How qcrew on the target can be changed.
const (
	Missing = "none"    // there is none, it can be installed
	Managed = "managed" // installed below the home by this way or the installer of qcrew
	Foreign = "foreign" // installed some other way, it is left alone
)

// Install is what the target has and where qcrew goes there.
type Install struct {
	OS, Arch string // as Go names them
	State    string // Missing, Managed or Foreign
	Path     string // of the program, without control characters
	Version  string // of the program there, "" if unknown
	SHA256   string // of the program there
}

// Detect finds out which system the target has and what qcrew on it is. It changes nothing.
func (s SSH) Detect(ctx context.Context) (Install, error) {
	out, err := s.ask(ctx, detectScript)
	var e *Error
	switch {
	// cmd.exe and PowerShell know no /bin/sh.
	case errors.As(err, &e) && (strings.Contains(e.Detail, "is not recognized") ||
		strings.Contains(e.Detail, "cannot find the path")):
		return Install{}, errWindows(s.Target)
	case err != nil:
		return Install{}, err
	}
	return parseInstall(s.Target, out)
}

func errWindows(target string) error {
	return fmt.Errorf("%s runs Windows, where qcrew cannot be installed from here yet", target)
}

// parseInstall reads the answer of detectScript, which another machine wrote.
func parseInstall(target, out string) (Install, error) {
	v := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if key, value, ok := strings.Cut(line, "="); ok {
			if _, seen := v[key]; !seen {
				v[key] = value
			}
		}
	}
	in := Install{State: v["state"], Path: v["path"], Version: versionWord(v["version"]), SHA256: v["sha256"]}
	var err error
	if in.OS, in.Arch, err = platform(target, v["os"], v["arch"]); err != nil {
		return in, err
	}
	switch {
	case v["sum"] != "ok":
		return in, fmt.Errorf("%s: sha256sum or shasum is needed there", target)
	case in.State != Missing && in.State != Managed && in.State != Foreign,
		len(in.Path) > maxPath || clean(in.Path) != in.Path || in.State != Foreign && !path.IsAbs(in.Path):
		return in, fmt.Errorf("%s: cannot tell where qcrew is installed there", target)
	}
	return in, nil
}

// platform translates the answers of uname into the names of Go.
func platform(target, system, machine string) (goos, goarch string, err error) {
	switch {
	case system == "Linux" || system == "Darwin":
		goos = strings.ToLower(system)
	case strings.HasPrefix(system, "MINGW") || strings.HasPrefix(system, "MSYS") || strings.HasPrefix(system, "CYGWIN"):
		return "", "", errWindows(target)
	default:
		return "", "", fmt.Errorf("%s: there is no qcrew for the system %q", target, clean(system))
	}
	switch machine {
	case "x86_64", "amd64":
		return goos, "amd64", nil
	case "arm64", "aarch64":
		return goos, "arm64", nil
	}
	return "", "", fmt.Errorf("%s: there is no qcrew for the architecture %q", target, clean(machine))
}

// versionWord takes the version from the line of "qcrew version".
func versionWord(line string) string {
	f := strings.Fields(line)
	if len(f) < 2 || f[0] != "qcrew" || len(f[1]) > 64 ||
		strings.Trim(f[1], "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789.+-") != "" {
		return ""
	}
	return f[1]
}

// Sum is the checksum of a program as Install.SHA256 names it.
func Sum(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Restart replaces the server of a session on the target with one of the program at in.Path, as
// "qcrew update" does: its programs go on.
func (s SSH) Restart(ctx context.Context, in Install, sessionName string) error {
	if _, err := session.Open(s.Layout, sessionName); err != nil { // the name goes into a shell command
		return err
	}
	out := head{max: maxAnswer}
	return s.Run(ctx, quote(in.Path)+" session restart "+sessionName+" </dev/null", nil, &out)
}
