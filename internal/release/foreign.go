package release

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
	"golang.org/x/crypto/ssh"
)

// noVersion stands for an installation whose version is unknown. It is above every release, so that the
// check for a direct update, which protects the data of an old installation, does not apply.
const noVersion = "v999999999.0.0"

// maxProgram bounds the program in an archive, as the kit does.
const maxProgram = 256 << 20

// Foreign is a release for another system.
type Foreign struct {
	client        selfupdate.Client
	target        selfupdate.Target
	version, goos string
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
	f := &Foreign{version: version, goos: goos, client: selfupdate.Client{
		RepositoryAPI: api, CurrentVersion: installed, MinimumVersion: "v0.0.0",
		ArchiveName: func(v string) string { return archiveFor(v, goos, goarch) }, UserAgent: program,
		Namespace: namespace, SignatureAsset: signature, TrustedKeys: []ssh.PublicKey{trusted},
		ProgramName: program, TransitionArgs: []string{TransitionCommand},
	}}
	for _, entry := range companions(goos) {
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
	files, err := unpack(prepared.Archive(), f.goos)
	if err != nil {
		return nil, nil, fmt.Errorf("read version %s: %w", f.version, err)
	}
	entry := "bin/" + programFile(f.goos)
	bin = files[entry]
	delete(files, entry)
	return bin, files, nil
}

// unpack returns the wanted files of an archive for goos that the kit has verified.
func unpack(archive []byte, goos string) (map[string][]byte, error) {
	wanted := append([]string{"bin/" + programFile(goos)}, companions(goos)...)
	files := map[string][]byte{}
	take := func(name string, open func() (io.ReadCloser, error)) error {
		name = strings.TrimPrefix(name, "./")
		if !slices.Contains(wanted, name) {
			return nil
		}
		r, err := open()
		if err != nil {
			return err
		}
		defer r.Close()
		files[name], err = io.ReadAll(io.LimitReader(r, maxProgram))
		return err
	}
	each := eachTarEntry
	if goos == "windows" {
		each = eachZipEntry
	}
	if err := each(archive, take); err != nil {
		return nil, err
	}
	if len(files) != len(wanted) {
		return nil, errors.New("the archive is incomplete")
	}
	return files, nil
}

type takeEntry func(name string, open func() (io.ReadCloser, error)) error

func eachTarEntry(archive []byte, take takeEntry) error {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return err
	}
	defer gz.Close()
	for r := tar.NewReader(gz); ; {
		h, err := r.Next()
		if err == io.EOF {
			return nil
		}
		if err == nil {
			err = take(h.Name, func() (io.ReadCloser, error) { return io.NopCloser(r), nil })
		}
		if err != nil {
			return err
		}
	}
}

func eachZipEntry(archive []byte, take takeEntry) error {
	r, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return err
	}
	for _, f := range r.File {
		if err := take(f.Name, f.Open); err != nil {
			return err
		}
	}
	return nil
}
