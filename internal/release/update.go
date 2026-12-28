package release

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
)

const (
	// checkTimeout bounds a look for a new version, also for a caller without a deadline.
	checkTimeout = 20 * time.Second
	// trialTimeout is long because a virus scanner may look at the new program first.
	trialTimeout = time.Minute
)

// ErrDevelopment means that the running program is no release and has nothing to update to.
var ErrDevelopment = errors.New("this is a development build, which has no newer version. Install a release to get updates")

// UnfinishedError means that the new version is installed, but its transitions are not complete. A server of the
// new version makes them again when it starts.
type UnfinishedError struct{ err error }

func (e *UnfinishedError) Error() string { return e.err.Error() }
func (e *UnfinishedError) Unwrap() error { return e.err }

// Updater finds releases that are newer than the running program and installs them in its place. Errors quote no
// control characters of a server.
type Updater struct{ client selfupdate.Client }

// New returns the updater of the running program, or ErrDevelopment.
func New() (*Updater, error) {
	exe, err := executable()
	if err != nil {
		return nil, err
	}
	api, key := source()
	return newUpdater(api, key, buildinfo.Version, exe)
}

// Installed is the program to run for the version that is installed now, which can be another than the running one.
func Installed() (string, error) { return executable() }

// executable is where the running program is installed, also once it has been replaced there.
func executable() (string, error) {
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return "", fmt.Errorf("find the installed program: %w", err)
	}
	return exe, nil
}

func newUpdater(api, key, version, exe string) (*Updater, error) {
	if version == "dev" {
		return nil, ErrDevelopment
	}
	trusted, _, _, _, err := ssh.ParseAuthorizedKey([]byte(key))
	if err != nil {
		return nil, fmt.Errorf("read the release key: %w", err)
	}
	u := &Updater{selfupdate.Client{
		RepositoryAPI: api, CurrentVersion: version, MinimumVersion: "v0.0.0",
		ArchiveName: archiveName, UserAgent: program + "/" + version,
		Namespace: namespace, SignatureAsset: signature, TrustedKeys: []ssh.PublicKey{trusted},
		ProgramName: program, Executable: exe, TransitionArgs: []string{TransitionCommand},
	}}
	for _, entry := range companions(runtime.GOOS) {
		u.client.Companions = append(u.client.Companions,
			selfupdate.Companion{Entry: entry, Path: filepath.Join(u.prefix(), filepath.FromSlash(entry))})
	}
	return u, nil
}

// Program is the path of the installed program, which is the new one after Install.
func (u *Updater) Program() string { return u.client.Executable }

// prefix is the folder that the installer was given.
func (u *Updater) prefix() string { return filepath.Dir(filepath.Dir(u.client.Executable)) }

// Preview has Check take release candidates too, the newest of both. It never offers an older version.
func (u *Updater) Preview(on bool) {
	u.client.Channel = selfupdate.ChannelStable
	if on {
		u.client.Channel = selfupdate.ChannelPrerelease
	}
}

// Check returns the newest release of the channel and whether it is newer than the running program. It changes nothing.
func (u *Updater) Check(ctx context.Context) (latest string, newer bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	r, err := u.client.Check(ctx)
	if err != nil {
		return "", false, clean("look for a new version", err)
	}
	return r.Latest, r.UpdateAvailable, nil
}

// Installable explains why the running program cannot replace itself, nil if it can.
func (u *Updater) Installable() error {
	exe := u.client.Executable
	st, err := os.Stat(filepath.Join(u.prefix(), filepath.FromSlash(license)))
	if filepath.Base(exe) != programFile(runtime.GOOS) || filepath.Base(filepath.Dir(exe)) != "bin" || err != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("%s was not installed with the installer of qcrew. Update it the way you installed it", exe)
	}
	dirs := []string{filepath.Dir(exe)}
	for _, c := range u.client.Companions {
		dirs = append(dirs, filepath.Dir(c.Path))
	}
	for _, dir := range dirs {
		f, err := os.CreateTemp(dir, ".qcrew-*")
		if errors.Is(err, os.ErrNotExist) {
			continue // is created if it can be
		}
		if err != nil {
			return fmt.Errorf("you cannot write to %s, so qcrew cannot be replaced there. "+
				"Update it the way you installed it, as the user who did", dir)
		}
		_ = f.Close()
		if err := os.Remove(f.Name()); err != nil {
			return err
		}
	}
	return nil
}

// Install downloads, verifies and installs the release called version, which Check has returned, and has it make its
// transitions. progress may be nil and gets the bytes loaded so far and their total, -1 if that is unknown.
//
// Until the files are replaced, the end of ctx ends it without a change. After an error the previous version is
// still in place, except with *UnfinishedError. Sessions are not touched, see session.RestartRunning.
func (u *Updater) Install(ctx context.Context, version string, progress func(done, total int64)) error {
	if err := u.Installable(); err != nil {
		return err
	}
	client := u.client
	client.Progress = progress
	var steps strings.Builder
	client.TransitionStderr = &steps
	target, err := client.Target(ctx, version)
	if err != nil {
		return clean("find version "+version, err)
	}
	if target.Older {
		return fmt.Errorf("version %s is older than this one", version)
	}
	prepared, err := client.Prepare(ctx, target)
	if err != nil {
		return clean("download version "+version, err)
	}
	runs, err := prepared.ReadsConfig(ctx, selfupdate.ConfigCheck{
		FileName: "none", Timeout: trialTimeout, Args: func(string) []string { return []string{"version"} }})
	if err == nil && !runs {
		err = errors.New("it ended with an error")
	}
	if err != nil {
		return clean("version "+version+" does not run on this machine", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// An abort from here on would leave transitions half made.
	result, err := client.InstallPrepared(context.WithoutCancel(ctx), prepared)
	if err == nil {
		return nil
	}
	if out := strings.TrimSpace(steps.String()); out != "" {
		err = fmt.Errorf("%w: %s", err, out)
	}
	err = clean("install version "+version, err)
	if result.Updated {
		return &UnfinishedError{err}
	}
	return err
}

// CleanUp removes programs that updates have moved aside on Windows. One that still runs, mostly to hold the programs
// of a session, stays for a later call.
func CleanUp() {
	if exe, err := executable(); err == nil {
		_ = selfupdate.CleanupLeftovers(exe)
	}
}
