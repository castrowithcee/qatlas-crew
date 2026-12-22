package release

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/installer"
	"github.com/castrowithcee/qatlas-kit/release/releasebuild"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"
)

// TestCheckWithStandInRelease runs the release check against a release whose program is a shell script.
func TestCheckWithStandInRelease(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in program is a shell script")
	}
	const version = "v0.0.0-test.1"
	params := installer.Params{Program: program, ReleasesURL: "https://releases.invalid/releases",
		Namespace: namespace, SignatureAsset: signature, TrustedKeys: releaseKeys(t), Targets: targets}
	assets := map[string][]byte{}
	var err error
	if assets["install.sh"], err = installer.Shell(params); err != nil {
		t.Fatal(err)
	}
	if assets["install.ps1"], err = installer.PowerShell(params); err != nil {
		t.Fatal(err)
	}
	body := []byte("#!/bin/sh\necho '" + program + " " + version + " (stand-in)'\n")
	for _, target := range targets {
		goos, goarch, _ := strings.Cut(target, "/")
		name := releasebuild.ArchiveName(program, version, goos, goarch)
		assets[name] = releasetest.Archive(t, name, releasetest.File{Name: "bin/" + program, Body: body})
	}
	assets["checksums.txt"] = releasetest.Checksums(assets)

	dir := t.TempDir()
	for name, data := range assets {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	checkRelease(t, dir, version)
}
