// The detection, the transfer and the replacement follow herdr
// (src/remote/attach.rs, Apache-2.0), see THIRD_PARTY_NOTICES.md.

package remote

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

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

// System names the system and architecture of the target for people, such as "Linux (amd64)".
func (in Install) System() string {
	name := in.OS
	switch in.OS {
	case "linux":
		name = "Linux"
	case "darwin":
		name = "macOS"
	case "windows":
		name = "Windows"
	}
	return name + " (" + in.Arch + ")"
}

// Detect finds out which system the target has and what qcrew on it is. It changes nothing.
func (s SSH) Detect(ctx context.Context) (Install, error) {
	c := commandLine{answering(detectScript), powershell(sayReady + detectWindows)}
	out, err := s.ask(ctx, c)
	if err == nil && unixOnWindows(out) {
		// The shell there is one of MSYS or Cygwin, but qcrew is a program for Windows.
		if out, err = s.askWith(ctx, c.windows); err == nil {
			s.noteWindows(true)
		}
	}
	if err != nil {
		return Install{}, err
	}
	return parseInstall(s.Target, out)
}

// unixOnWindows says whether uname in the answer of detectScript names a Unix shell on Windows.
func unixOnWindows(out string) bool {
	return slices.ContainsFunc([]string{"MINGW", "MSYS", "CYGWIN"}, func(prefix string) bool {
		return strings.HasPrefix(out, "os="+prefix) || strings.Contains(out, "\nos="+prefix)
	})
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
	absolute, limit := path.IsAbs(in.Path), maxPath
	if v["os"] == "Windows" {
		absolute, limit = windowsAbs(in.Path), maxWindowsPath
	}
	var err error
	if in.OS, in.Arch, err = platform(target, v["os"], v["arch"]); err != nil {
		return in, err
	}
	switch {
	case v["sum"] != "ok":
		return in, fmt.Errorf("%s: sha256sum or shasum is needed there", target)
	case in.State != Missing && in.State != Managed && in.State != Foreign,
		len(in.Path) > limit || Clean(in.Path) != in.Path || in.State != Foreign && !absolute:
		return in, fmt.Errorf("%s: cannot tell where qcrew is installed there", target)
	}
	return in, nil
}

// platform translates the answers of uname, or of Windows, into the names of Go.
func platform(target, system, machine string) (goos, goarch string, err error) {
	switch system {
	case "Linux", "Darwin", "Windows":
		goos = strings.ToLower(system)
	default:
		return "", "", fmt.Errorf("%s: there is no qcrew for the system %q", target, Clean(system))
	}
	switch strings.ToLower(machine) {
	case "x86_64", "amd64":
		return goos, "amd64", nil
	case "arm64", "aarch64":
		return goos, "arm64", nil
	}
	return "", "", fmt.Errorf("%s: there is no qcrew for the architecture %q", target, Clean(machine))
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

const (
	// licenseFile marks an installation of qcrew.
	licenseFile = "share/doc/qcrew/LICENSE"
	// ownLicense is its text for a program that came without the files of a release.
	ownLicense = "qcrew is licensed under Apache-2.0: https://github.com/castrowithcee/qatlas-crew\n"
	// transferTimeout bounds one file, also over a slow line.
	transferTimeout = 15 * time.Minute
	restartTimeout  = time.Minute
)

// Delivery is what is to be installed on a target.
type Delivery struct {
	Label string // of the version, for the question before
	Local bool   // the program is a file of this machine, not a release
	// Load returns the program and the files next to it by their path below the prefix. progress may be nil.
	Load func(ctx context.Context, progress func(done, total int64)) (program []byte, companions map[string][]byte, err error)
}

// Way says how it gets to the target, for the question before.
func (d *Delivery) Way() string {
	if d.Local {
		return "This computer puts the program you named there over SSH."
	}
	return "This computer downloads the version for that system and puts it there over SSH."
}

// Deliver loads d and installs it at in.Path. It leaves the previous version unchanged if anything fails.
func (s SSH) Deliver(ctx context.Context, in Install, d *Delivery, progress func(done, total int64)) error {
	program, companions, err := d.Load(ctx, progress)
	if err == nil {
		err = s.Install(ctx, in, program, companions)
	}
	if err != nil {
		return fmt.Errorf("qcrew was not installed on %s, what was there is unchanged: %w", s.Target, err)
	}
	return nil
}

// installation is what the scripts are made from.
type installation struct {
	dest  string   // of the program
	files []string // next to it, by their path below the prefix
	token string   // in the names of all files until they are in place
	// replaces is the checksum the program there must still have when it is replaced, "" for any.
	replaces string
}

// changedThere is what the scripts say instead of replacing a program that is not the expected one.
const changedThere = "qcrew there has changed meanwhile, it is left as it is"

// installScripts are the steps of an installation as command lines for the target.
type installScripts interface {
	// receive stores its input for the file called name if it has the checksum sum, and otherwise leaves nothing.
	receive(name, sum string) string
	// commit does so for the program, tries it, and then puts all files in place, the program last.
	commit(sum string) string
	// discard removes what receive has stored.
	discard() string
}

// Install transfers program and the files next to it, by their path below the prefix, and replaces
// qcrew at in.Path. It leaves the previous version unchanged if anything fails, also if the program there
// is no longer the one in has, which another client may have replaced meanwhile.
func (s SSH) Install(ctx context.Context, in Install, program []byte, companions map[string][]byte) (err error) {
	token, err := newID()
	if err != nil {
		return err
	}
	i := installation{dest: in.Path, files: slices.Sorted(maps.Keys(companions)), token: token}
	if in.State == Managed {
		i.replaces = in.SHA256
	}
	var scripts installScripts = posixInstall(i)
	if in.OS == "windows" {
		scripts = windowsInstall(i)
	}
	defer func() {
		if err != nil && len(i.files) > 0 { // ctx may have ended
			clear, cancel := context.WithTimeout(context.Background(), queryTimeout)
			defer cancel()
			_ = s.run(clear, scripts.discard(), nil, io.Discard)
		}
	}()
	for _, name := range i.files {
		if err := s.send(ctx, scripts.receive(name, Sum(companions[name])), companions[name]); err != nil {
			return err
		}
	}
	return s.send(ctx, scripts.commit(Sum(program)), program)
}

// send runs line on the target with body as its input.
func (s SSH) send(ctx context.Context, line string, body []byte) error {
	ctx, cancel := context.WithTimeout(ctx, transferTimeout)
	defer cancel()
	return s.run(ctx, line, bytes.NewReader(body), &head{})
}

// Restart replaces the server of a session on the target with one of the program at in.Path, as
// "qcrew update" does: its programs go on.
func (s SSH) Restart(ctx context.Context, in Install, sessionName string) error {
	if _, err := session.Open(s.Layout, sessionName); err != nil { // the name goes into a shell command
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, restartTimeout)
	defer cancel()
	line := answering(quote(in.Path) + " session restart " + sessionName + " </dev/null")
	if in.OS == "windows" {
		line = powershell(sayReady + "Quit (Run " + literal(in.Path) + " 'session restart " + sessionName + "')")
	}
	out := head{max: maxAnswer}
	return s.run(ctx, line, nil, &out)
}
