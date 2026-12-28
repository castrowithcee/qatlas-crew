// The choice of what to install on another machine follows herdr
// (src/remote/attach.rs, Apache-2.0), see THIRD_PARTY_NOTICES.md.

// Package setup finds the qcrew that belongs on another machine, for the command
// line and for the user interface.
package setup

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/castrowithcee/qatlas-kit/selfupdate"

	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/release"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
)

const (
	// EnvProgram names a program that is installed on other machines instead of a release.
	EnvProgram = "QCREW_REMOTE_BINARY"
	maxProgram = 256 << 20
)

// Wanted is what belongs on a target that has in, nil if what is there fits.
func Wanted(ctx context.Context, in remote.Install) (*remote.Delivery, error) {
	if file := os.Getenv(EnvProgram); file != "" {
		program, err := readProgram(file)
		if err != nil || in.State != remote.Missing && in.SHA256 == remote.Sum(program) {
			return nil, err
		}
		return &remote.Delivery{Label: "the program " + file, Local: true, Load: func(context.Context, func(done, total int64)) ([]byte, map[string][]byte, error) {
			return program, nil, nil
		}}, nil
	}
	if buildinfo.Version == "dev" {
		if in.State != remote.Missing {
			return nil, nil
		}
		return nil, fmt.Errorf("this is a development build, which has no release to install. Name a program for "+
			"%s in %s", in.System(), EnvProgram)
	}
	if in.Version == buildinfo.Version {
		return nil, nil
	}
	found, err := release.FindForeign(ctx, buildinfo.Version, in.Version, in.OS, in.Arch)
	var none *selfupdate.TargetError
	if errors.As(err, &none) {
		return nil, fmt.Errorf("there is no qcrew %s for %s to install: %w", buildinfo.Version, in.System(), none)
	}
	if err != nil || found.Newer {
		return nil, err
	}
	return &remote.Delivery{Label: buildinfo.Version, Load: found.Load}, nil
}

func readProgram(file string) ([]byte, error) {
	st, err := os.Stat(file)
	if err == nil && (!st.Mode().IsRegular() || st.Size() == 0 || st.Size() > maxProgram) {
		err = errors.New("it is no program file")
	}
	var b []byte
	if err == nil {
		b, err = os.ReadFile(file)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", EnvProgram, err)
	}
	return b, nil
}
