// The question before an installation on another machine follows herdr
// (src/remote/attach.rs, Apache-2.0), see THIRD_PARTY_NOTICES.md.

package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/release"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
)

const (
	// envRemoteBinary names a program that is installed on other machines instead of a release.
	envRemoteBinary = "QCREW_REMOTE_BINARY"
	maxRemoteBinary = 256 << 20
	restartTimeout  = time.Minute
)

// offer is one offer to install or update qcrew on a target.
type offer struct {
	ssh      remote.SSH
	terminal *os.File // to ask in, nil without one
	out      io.Writer
}

// delivery is what would be installed.
type delivery struct {
	label string // of the version, for the question
	load  func(context.Context) (program []byte, companions map[string][]byte, err error)
}

// run makes qcrew on the target fit this one, only after a question. It returns nil if nothing is needed
// or an older qcrew there stays, and an error if qcrew is missing there afterwards or an installation failed.
func (o offer) run(ctx context.Context) error {
	var in remote.Install
	err := reach(ctx, o.ssh, o.terminal, o.out, func() (err error) {
		in, err = o.ssh.Detect(ctx)
		return err
	})
	if errors.Is(err, remote.ErrNotInstalled) || errors.Is(err, remote.ErrFailed) {
		return nil // the connection says what is wrong
	}
	if err != nil {
		return err
	}
	d, err := o.wanted(ctx, in)
	switch {
	case err != nil && in.State != remote.Missing:
		fmt.Fprintf(o.out, "qcrew on %s was not checked for an update: %v\n", o.ssh.Target, err)
		return nil
	case err != nil:
		return fmt.Errorf("qcrew is not installed on %s: %w", o.ssh.Target, err)
	case d == nil:
		return nil
	case in.State == remote.Foreign:
		fmt.Fprintf(o.out, "qcrew at %s on %s was not installed by qcrew or its installer. It is left as it is, "+
			"update it the way you installed it.\n", visible(in.Path, ""), o.ssh.Target)
		return nil
	}
	yes, err := o.consent(in, d)
	if err != nil || !yes {
		return err
	}
	return o.install(ctx, in, d)
}

// wanted is what belongs on the target, nil if what is there fits.
func (o offer) wanted(ctx context.Context, in remote.Install) (*delivery, error) {
	if file := os.Getenv(envRemoteBinary); file != "" {
		program, err := readProgram(file)
		if err != nil || in.State != remote.Missing && in.SHA256 == remote.Sum(program) {
			return nil, err
		}
		return &delivery{"the program " + file, func(context.Context) ([]byte, map[string][]byte, error) {
			return program, nil, nil
		}}, nil
	}
	if buildinfo.Version == "dev" {
		if in.State != remote.Missing {
			return nil, nil
		}
		return nil, fmt.Errorf("this is a development build, which has no release to install. Name a program for "+
			"%s/%s in %s", in.OS, in.Arch, envRemoteBinary)
	}
	if in.Version == buildinfo.Version {
		return nil, nil
	}
	found, err := release.FindForeign(ctx, buildinfo.Version, in.Version, in.OS, in.Arch)
	if err != nil || found.Newer {
		return nil, err
	}
	return &delivery{buildinfo.Version, func(ctx context.Context) ([]byte, map[string][]byte, error) {
		return found.Load(ctx, o.progress())
	}}, nil
}

func readProgram(file string) ([]byte, error) {
	st, err := os.Stat(file)
	if err == nil && (!st.Mode().IsRegular() || st.Size() == 0 || st.Size() > maxRemoteBinary) {
		err = errors.New("it is no program file")
	}
	var b []byte
	if err == nil {
		b, err = os.ReadFile(file)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", envRemoteBinary, err)
	}
	return b, nil
}

func (o offer) progress() func(done, total int64) {
	if o.terminal == nil {
		return nil
	}
	return downloadProgress(o.out, buildinfo.Version)
}

// consent asks before qcrew is installed. Without a terminal or a yes nothing changes: that is an error
// only where qcrew is missing.
func (o offer) consent(in remote.Install, d *delivery) (bool, error) {
	missing := in.State == remote.Missing
	question := fmt.Sprintf("Install qcrew (%s) on %s at %s?", d.label, o.ssh.Target, visible(in.Path, ""))
	if !missing {
		question = fmt.Sprintf("Update qcrew on %s at %s from %s to %s?", o.ssh.Target, visible(in.Path, ""),
			cmp.Or(in.Version, "an unknown version"), d.label)
	}
	if o.terminal == nil {
		if missing {
			return false, fmt.Errorf("%w: %s has no qcrew, and installing it needs a terminal to ask in. "+
				"Run 'qcrew machine add' or 'qcrew machine reconnect' in one", remote.ErrNotInstalled, o.ssh.Target)
		}
		fmt.Fprintf(o.out, "qcrew on %s can be updated in a terminal. It stays as it is.\n", o.ssh.Target)
		return false, nil
	}
	if o.confirm(question) {
		return true, nil
	}
	if missing {
		return false, fmt.Errorf("%w: nothing was installed on %s", remote.ErrNotInstalled, o.ssh.Target)
	}
	fmt.Fprintf(o.out, "qcrew on %s stays as it is.\n", o.ssh.Target)
	return false, nil
}

// confirm asks a question whose default is no.
func (o offer) confirm(question string) bool {
	fmt.Fprintf(o.out, "%s [y/N] ", question)
	var line []byte
	// Byte by byte: what follows belongs to whoever reads next.
	for b := make([]byte, 1); len(line) < 16; {
		if n, err := o.terminal.Read(b); n != 1 || err != nil {
			return false
		}
		if b[0] == '\n' || b[0] == '\r' {
			break
		}
		line = append(line, b[0])
	}
	answer := strings.ToLower(strings.TrimSpace(string(line)))
	return answer == "y" || answer == "yes"
}

func (o offer) install(ctx context.Context, in remote.Install, d *delivery) error {
	// Not earlier: an interrupt has to end a question too.
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	program, companions, err := d.load(ctx)
	if err == nil {
		err = o.ssh.Install(ctx, in, program, companions)
	}
	if err != nil {
		return fmt.Errorf("qcrew was not installed on %s, what was there is unchanged: %w", o.ssh.Target, err)
	}
	fmt.Fprintf(o.out, "Installed qcrew (%s) on %s.\n", d.label, o.ssh.Target)
	o.restart(ctx, in)
	return nil
}

// restart offers to replace the servers that still run the version before.
func (o offer) restart(ctx context.Context, in remote.Install) {
	names, err := o.ssh.Sessions(ctx)
	if err != nil {
		fmt.Fprintf(o.out, "Cannot see which sessions run on %s: %v\n", o.ssh.Target, err)
		return
	}
	if len(names) == 0 {
		return
	}
	list := strings.Join(names, ", ")
	if !o.confirm(fmt.Sprintf("Restart the server of %s on %s with the new version? Programs in them go on.",
		list, o.ssh.Target)) {
		fmt.Fprintf(o.out, "The server of %s on %s keeps running the version before, with its programs, until you run "+
			"'qcrew session restart NAME' there.\n", list, o.ssh.Target)
		return
	}
	for _, name := range names {
		ctx, cancel := context.WithTimeout(ctx, restartTimeout)
		err := o.ssh.Restart(ctx, in, name)
		cancel()
		if err != nil {
			fmt.Fprintf(o.out, "Session %q was not restarted, its programs go on: %v\n", name, err)
			continue
		}
		fmt.Fprintf(o.out, "Session %q restarted.\n", name)
	}
}
