package session

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

const (
	// launcherTimeout is how long launchd may take to run the launcher. It
	// leaves time to start the server without it.
	launcherTimeout = startTimeout / 2
	// removeTimeout is how long a job may take to end and to be removed.
	removeTimeout = 2 * time.Second
)

var errRemote = errors.New("started over SSH")

// launch starts the server outside of the terminal app, following herdr
// (Apache-2.0, see THIRD_PARTY_NOTICES.md).
//
// Whatever a terminal app starts stays in its launchd job and its resource
// coalition, in a session of its own too, and macOS ends all of it when the
// app quits. So launchd runs a launcher as a job of its own in the GUI domain
// of the user. The launcher starts the server and ends, so that the server is
// no running GUI job, which a logout would stop.
//
// An SSH login is outside of any terminal app already, and without a GUI
// domain there is none.
func launch(c launchCommand) (*process, error) {
	p, err := launchJob(c)
	if !errors.Is(err, errNoLauncher) {
		return p, err
	}
	if !errors.Is(err, errRemote) {
		slog.New(slog.NewTextHandler(c.log, nil)).Warn("server starts without launchd and may end with its terminal app", "err", err)
	}
	return launchDirect(c)
}

func launchJob(c launchCommand) (*process, error) {
	if os.Getenv("SSH_CONNECTION") != "" {
		return nil, fmt.Errorf("%w: %w", errNoLauncher, errRemote)
	}
	ctx, cancel := context.WithTimeout(context.Background(), launcherTimeout)
	defer cancel()
	domain := "gui/" + strconv.Itoa(os.Getuid())
	listing, err := launchctl(ctx, "print", domain)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errNoLauncher, err)
	}
	removeOldJobs(ctx, domain, listing)

	// Not in $TMPDIR, whose path can be too long for a socket.
	dir, err := os.MkdirTemp("/tmp", "qcrew-") // only this user can enter it
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errNoLauncher, err)
	}
	defer os.RemoveAll(dir)
	addr := filepath.Join(dir, "env")
	l, err := proto.Listen(addr)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errNoLauncher, err)
	}
	defer l.Close()
	label := jobLabel(os.Getpid(), time.Now())
	args := slices.Concat([]string{c.exe}, c.args, []string{LauncherFlag, addr})
	if err := submitJob(ctx, domain, filepath.Join(dir, "job.plist"), label, args); err != nil {
		return nil, fmt.Errorf("%w: %w", errNoLauncher, err)
	}
	deadline, _ := ctx.Deadline()
	p, err := askLauncher(l, c.env, deadline)
	if err != nil {
		removeJob(domain + "/" + label)
		return nil, err
	}
	hangUp := p.release
	p.release = func() {
		hangUp()
		removeJob(domain + "/" + label)
	}
	return p, nil
}

// submitJob has launchd run args once. launchd reads the file only now.
func submitJob(ctx context.Context, domain, path, label string, args []string) error {
	job, err := jobFile(label, args, currentUmask())
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(job)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	_, err = launchctl(ctx, "bootstrap", domain, path)
	if ctx.Err() != nil {
		removeJob(domain + "/" + label) // the answer is missing, not the job
	}
	return err
}

// currentUmask returns the umask of this process, which launchd would replace.
func currentUmask() int {
	mask := syscall.Umask(0o077) // the only way to read it is to set it
	syscall.Umask(mask)
	return mask
}

// removeOldJobs removes what is left of launchers whose client was killed.
func removeOldJobs(ctx context.Context, domain, listing string) {
	for _, label := range oldJobs(listing, time.Now()) {
		target := domain + "/" + label
		if running, err := jobRuns(ctx, target); err == nil && !running {
			_, _ = launchctl(ctx, "bootout", target)
		}
	}
}

// removeJob removes the job once it has ended. launchd would otherwise keep it
// until the user logs out. One that does not end is left to a later start.
func removeJob(target string) {
	ctx, cancel := context.WithTimeout(context.Background(), removeTimeout)
	defer cancel()
	for {
		running, err := jobRuns(ctx, target)
		if err != nil {
			return
		}
		if !running {
			_, _ = launchctl(ctx, "bootout", target)
			return
		}
		time.Sleep(pollInterval)
	}
}

// jobRuns fails if the job does not exist.
func jobRuns(ctx context.Context, target string) (bool, error) {
	out, err := launchctl(ctx, "print", target)
	for line := range strings.Lines(out) {
		if strings.HasPrefix(strings.TrimSpace(line), "pid = ") {
			return true, err
		}
	}
	return false, err
}

func launchctl(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "/bin/launchctl", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("launchctl %s: %w: %s", args[0], err, bytes.TrimSpace(stderr.Bytes()))
	}
	return string(out), nil
}
