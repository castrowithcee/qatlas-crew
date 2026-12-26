package release

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/installer"
	"github.com/castrowithcee/qatlas-kit/release/releasebuild"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"
)

// TestCheckWithStandInRelease runs the release check against a release whose program is a shell script, on
// Windows this test binary.
func TestCheckWithStandInRelease(t *testing.T) {
	const version = standInVersion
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
		file := releasetest.File{Name: "bin/" + program, Body: body}
		if goos == "windows" {
			file.Name += ".exe"
			if target == runtime.GOOS+"/"+runtime.GOARCH {
				file.Body = testBinary(t)
			}
		}
		assets[name] = releasetest.Archive(t, name, file)
	}
	assets["checksums.txt"] = releasetest.Checksums(assets)

	dir := t.TempDir()
	for name, data := range assets {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The step of the release that adds the schema, as the workflow runs it.
	add := exec.Command("sh", "tools/release-schema.sh", dir)
	add.Dir = filepath.Join("..", "..")
	if out, err := add.CombinedOutput(); err != nil {
		t.Fatalf("release-schema.sh: %v\n%s", err, out)
	}
	checkRelease(t, dir, version)
}
