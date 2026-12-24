package release

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
	"golang.org/x/crypto/ssh"
)

// noVersion stands for an installation whose version is unknown. It is above every release, so that the
// check for a direct update, which protects the data of an old installation, does not apply.
const noVersion = "v999999999.0.0"

// maxProgram bounds the program in an archive, as the kit does.
const maxProgram = 256 << 20

// Foreign is a release for another system, one of the tar.gz archives for Linux and macOS.
type Foreign struct {
	client  selfupdate.Client
	target  selfupdate.Target
	version string
	// Newer says that the installed version is newer than this release.
	Newer bool
}

// FindForeign looks up the release called version for goos and goarch, which replaces installed there.
// installed is "" without an installation or if its version is unknown. It loads no program.
func FindForeign(ctx context.Context, version, installed, goos, goarch string) (*Foreign, error) {
	api, key := source()
	return findForeign(ctx, api, key, version, installed, goos, goarch)
}

func findForeign(ctx context.Context, api, key, version, installed, goos, goarch string) (*Foreign, error) {
	if version == "dev" {
		return nil, ErrDevelopment
	}
	trusted, _, _, _, err := ssh.ParseAuthorizedKey([]byte(key))
	if err != nil {
		return nil, fmt.Errorf("read the release key: %w", err)
	}
	known := releaseVersion(installed)
	if !known {
		installed = noVersion
	}
	f := &Foreign{version: version, client: selfupdate.Client{
		RepositoryAPI: api, CurrentVersion: installed, MinimumVersion: "v0.0.0",
		ArchiveName: func(v string) string { return archiveFor(v, goos, goarch) }, UserAgent: program,
		Namespace: namespace, SignatureAsset: signature, TrustedKeys: []ssh.PublicKey{trusted},
		ProgramName: program, TransitionArgs: []string{TransitionCommand},
	}}
	for _, entry := range append([]string{manpage}, documents...) {
		f.client.Companions = append(f.client.Companions, selfupdate.Companion{Entry: entry})
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	if f.target, err = f.client.Target(ctx, version); err != nil {
		return nil, clean("find version "+version+" for "+goos+"/"+goarch, err)
	}
	f.Newer = known && f.target.Older
	return f, nil
}

// releaseVersion says whether s can be the version of a release, which the kit needs to compare.
func releaseVersion(s string) bool {
	core, _, _ := strings.Cut(strings.TrimPrefix(s, "v"), "-")
	parts := strings.Split(core, ".")
	for _, p := range parts {
		if p == "" || strings.Trim(p, "0123456789") != "" || len(p) > 1 && p[0] == '0' {
			return false
		}
	}
	return strings.HasPrefix(s, "v") && len(parts) == 3
}

// Load downloads the release, checks its signature and checksums as for an update, and returns the program
// and the files next to it by their path below the prefix.
func (f *Foreign) Load(ctx context.Context, progress func(done, total int64)) (bin []byte, companions map[string][]byte, err error) {
	client := f.client
	client.Progress = progress
	prepared, err := client.Prepare(ctx, f.target)
	if err != nil {
		return nil, nil, clean("download version "+f.version, err)
	}
	files, err := unpack(prepared.Archive())
	if err != nil {
		return nil, nil, fmt.Errorf("read version %s: %w", f.version, err)
	}
	bin = files["bin/"+program]
	delete(files, "bin/"+program)
	return bin, files, nil
}

// unpack returns the wanted files of an archive that the kit has verified.
func unpack(archive []byte) (map[string][]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	wanted := map[string]bool{"bin/" + program: true, manpage: true}
	for _, d := range documents {
		wanted[d] = true
	}
	files := map[string][]byte{}
	for r := tar.NewReader(gz); ; {
		h, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		name := strings.TrimPrefix(h.Name, "./")
		if !wanted[name] {
			continue
		}
		if files[name], err = io.ReadAll(io.LimitReader(r, maxProgram)); err != nil {
			return nil, err
		}
	}
	if len(files) != len(wanted) {
		return nil, errors.New("the archive is incomplete")
	}
	return files, nil
}
