package release

import (
	"bytes"
	"context"
	"encoding/base64"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/release/releasebuild"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"

	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

var targets = []string{"linux/amd64", "linux/arm64", "darwin/amd64", "darwin/arm64", "windows/amd64", "windows/arm64"}

func TestReleaseInstalls(t *testing.T) {
	dir := os.Getenv("QCREW_RELEASE_DIR")
	if dir == "" {
		t.Skip("QCREW_RELEASE_DIR is not set")
	}
	if !filepath.IsAbs(dir) { // relative to the module root
		dir = filepath.Join("..", "..", filepath.FromSlash(dir))
	}
	checkRelease(t, dir, os.Getenv("QCREW_RELEASE_VERSION"))
}

// checkRelease checks the assets in dir and installs them on this system, signed with a throwaway key.
func checkRelease(t *testing.T, dir, version string) {
	t.Helper()
	assets := readAssets(t, dir)
	checkComplete(t, assets, version)

	name := "install.sh"
	if runtime.GOOS == "windows" {
		name = "install.ps1"
	}
	original := assets[name]
	signer := releasetest.NewSigner(t)
	key := signer.PublicKey()
	script := replaceKeys(t, original, key.Type()+" "+base64.StdEncoding.EncodeToString(key.Marshal()))

	signed := maps.Clone(assets)
	signed[signature] = releasetest.Sign(t, signer, namespace, "sha512", assets["checksums.txt"])
	archive := releasebuild.ArchiveName(program, version, runtime.GOOS, runtime.GOARCH)

	t.Run("unchanged installer rejects the throwaway signature", func(t *testing.T) {
		rejected(t, original, signed, version, "signature")
	})
	t.Run("changed checksums.txt", func(t *testing.T) {
		bad := maps.Clone(signed)
		bad["checksums.txt"] = append(slices.Clone(bad["checksums.txt"]), '\n')
		rejected(t, script, bad, version, "signature")
	})
	t.Run("changed archive", func(t *testing.T) {
		bad := maps.Clone(signed)
		bad[archive] = append(slices.Clone(bad[archive]), 0)
		rejected(t, script, bad, version, "SHA-256")
	})
	t.Run("install", func(t *testing.T) {
		m := newMachine(t, script, signed, version)
		if out, err := m.install(t); err != nil {
			t.Fatalf("installer failed: %v\n%s", err, out)
		}
		checkInstalled(t, m, version)
	})
	t.Run("install while an older version runs", func(t *testing.T) {
		checkInstallsBesideRunning(t, newMachine(t, script, signed, version))
	})
}

// checkInstallsBesideRunning installs over the previous version while the one before that still runs. Only
// Windows keeps the file of a running program from being replaced.
func checkInstallsBesideRunning(t *testing.T, m *machine) {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("a running program holds its file on Windows only")
	}
	if err := os.MkdirAll(filepath.Dir(m.program()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(m.program(), testBinary(t), 0o700); err != nil {
		t.Fatal(err)
	}
	running := startHold(t, m.program())
	old := m.program() + ".old"
	// Windows lets a running program be renamed, but not while another process, such as a virus scanner, holds the
	// new file.
	var renameErr error
	if !testutil.Wait(deadline, func() bool {
		renameErr = os.Rename(m.program(), old)
		return renameErr == nil
	}) {
		t.Fatalf("the running program could not be renamed within %s: %v", deadline, renameErr)
	}
	if err := os.Remove(old); err == nil {
		t.Fatal("the running program does not hold its file")
	}
	if err := os.WriteFile(m.program(), []byte("previous"), 0o700); err != nil {
		t.Fatal(err)
	}

	if out, err := m.install(t); err != nil {
		t.Fatalf("installer failed: %v\n%s", err, out)
	}
	checkInstalled(t, m, m.version)
	aside, err := filepath.Glob(old + "-*")
	if err != nil || len(aside) != 1 {
		t.Fatalf("the previous program is in %v, %v, want one file", aside, err)
	}
	if got, err := os.ReadFile(aside[0]); err != nil || string(got) != "previous" {
		t.Errorf("the previous program = %q, %v", got, err)
	}
	if got := running.where(); got == "" {
		t.Error("the running program ended")
	}
	_ = running.in.Close()
	if err := running.cmd.Wait(); err != nil {
		t.Errorf("the running program did not run on: %v", err)
	}
}

func readAssets(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	assets := map[string][]byte{}
	for _, e := range entries {
		if assets[e.Name()], err = os.ReadFile(filepath.Join(dir, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	return assets
}

// schemaAsset is the published API schema, which tools/release-schema.sh adds to the assets.
const schemaAsset = "qcrew-api.schema.json"

// checkComplete wants exactly the six archives, both installers, the API schema and checksums.txt over all
// of them.
func checkComplete(t *testing.T, assets map[string][]byte, version string) {
	t.Helper()
	want := []string{"checksums.txt", "install.ps1", "install.sh", schemaAsset}
	for _, target := range targets {
		goos, goarch, _ := strings.Cut(target, "/")
		want = append(want, releasebuild.ArchiveName(program, version, goos, goarch))
	}
	slices.Sort(want)
	if got := slices.Sorted(maps.Keys(assets)); !slices.Equal(got, want) {
		t.Fatalf("release holds %v, want %v", got, want)
	}
	listed := maps.Clone(assets)
	delete(listed, "checksums.txt")
	if !bytes.Equal(assets["checksums.txt"], releasetest.Checksums(listed)) {
		t.Fatalf("checksums.txt does not match the assets:\n%s", assets["checksums.txt"])
	}
}

// replaceKeys swaps every release key that script embeds for key.
func replaceKeys(t *testing.T, script []byte, key string) []byte {
	t.Helper()
	for _, k := range releaseKeys(t) {
		old := []byte(k.Type() + " " + base64.StdEncoding.EncodeToString(k.Marshal()))
		if n := bytes.Count(script, old); n != 1 {
			t.Fatalf("installer embeds a release key %d times, want once", n)
		}
		script = bytes.Replace(script, old, []byte(key), 1)
	}
	return script
}

// rejected runs the installer and wants it to fail for reason and to leave nothing behind.
func rejected(t *testing.T, script []byte, assets map[string][]byte, version, reason string) {
	t.Helper()
	m := newMachine(t, script, assets, version)
	out, err := m.install(t)
	if err == nil || !strings.Contains(out, reason) {
		t.Errorf("installer: err = %v, want a failure naming %q\n%s", err, reason, out)
	}
	for _, path := range []string{m.program(), filepath.Join(m.root, "prefix"), filepath.Join(m.root, "user-path.txt")} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("installer left %s behind: %v", path, err)
		}
	}
	// Windows PowerShell writes its own caches below the profile, so HOME is checked elsewhere only.
	if runtime.GOOS == "windows" {
		return
	}
	if home, err := os.ReadDir(filepath.Join(m.root, "home")); err != nil || len(home) != 0 {
		t.Errorf("installer wrote into HOME: %v, %v", home, err)
	}
}

func checkInstalled(t *testing.T, m *machine, version string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, m.program(), "version").CombinedOutput()
	if err != nil || !strings.HasPrefix(string(out), program+" "+version+" ") {
		t.Errorf("installed program: %v, printed %q, want version %s", err, out, version)
	}
}
