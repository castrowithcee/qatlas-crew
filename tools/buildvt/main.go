// Command buildvt downloads libghostty-vt, verifies its checksums and builds it
// with Zig into build/libghostty-vt, the prefix the cgo bindings link against.
// With -target it builds for another system, into the prefix given by -prefix.
package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	version = "1.1.0"
	baseURL = "https://release.files.ghostty.org/libghostty-vt/" + version + "/"
	srcName = "libghostty-vt-" + version
	srcSum  = "e6bc7f1299b57c74c61fbf8d8a05cc102974d0a848731dae568bb7a362eee570"
	depsSum = "a4165a3ad16193a0740eb77d1b1379d43cfd90f42d42a89bf74ce21794eb5ac8"
	// The suffix names the state of the patches in patch.go.
	stampFmt = ".built-" + version + "-p2"
)

func main() {
	target := flag.String("target", "", "build for this GOOS/GOARCH, not for this machine")
	prefix := flag.String("prefix", filepath.Join("build", "libghostty-vt"), "output directory, replaced as a whole")
	flag.Parse()
	if err := run(*prefix, *target); err != nil {
		fmt.Fprintln(os.Stderr, "buildvt:", err)
		os.Exit(1)
	}
}

// zigTargets are the Zig targets that qcrew is released for. The glibc version is the oldest that runs qcrew.
// The justfile links with the same targets.
var zigTargets = map[string]string{
	"linux/amd64":   "x86_64-linux-gnu.2.28",
	"linux/arm64":   "aarch64-linux-gnu.2.28",
	"darwin/amd64":  "x86_64-macos.13.0",
	"darwin/arm64":  "aarch64-macos.13.0",
	"windows/amd64": "x86_64-windows-gnu",
	"windows/arm64": "aarch64-windows-gnu",
}

func run(prefix, target string) error {
	zigTarget, err := zigTargetFor(target)
	if err != nil {
		return err
	}
	if prefix, err = resolvePrefix(prefix); err != nil {
		return err
	}
	stamp := filepath.Join(prefix, stampFmt)
	if _, err := os.Stat(stamp); err == nil {
		return nil
	}
	// A fresh prefix drops the stamp of an older build.
	work := prefix + "-work"
	for _, dir := range []string{prefix, work} {
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
	}
	if err := fetchAndUnpack(srcName+".tar.gz", srcSum, work); err != nil {
		return err
	}
	if err := fetchAndUnpack(srcName+"-deps.tar.gz", depsSum, work); err != nil {
		return err
	}
	if err := applyPatches(filepath.Join(work, srcName)); err != nil {
		return err
	}
	cmd := zigBuild(prefix, work, zigTarget)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("zig build: %w", err)
	}
	// Never stamp a prefix the cgo bindings cannot use.
	if _, err := os.Stat(filepath.Join(prefix, "lib", "pkgconfig", "libghostty-vt-static.pc")); err != nil {
		return fmt.Errorf("zig build produced no pkg-config file: %w", err)
	}
	if err := os.WriteFile(stamp, nil, 0o644); err != nil {
		return err
	}
	return os.RemoveAll(work)
}

// zigBuild returns the command that builds the source unpacked in work into prefix.
func zigBuild(prefix, work, zigTarget string) *exec.Cmd {
	args := []string{"build", "--prefix", prefix,
		"--system", filepath.Join(work, srcName+"-deps"),
		"-Doptimize=ReleaseFast", "-Dcpu=baseline"}
	if zigTarget != "" {
		args = append(args, "-Dtarget="+zigTarget)
	}
	// The build reads the tags of the current commit and fails on a tag of qcrew, so Git must not find its repository.
	ceiling := filepath.Dir(work)
	if old := os.Getenv("GIT_CEILING_DIRECTORIES"); old != "" {
		ceiling += string(os.PathListSeparator) + old
	}
	cmd := exec.Command("zig", args...)
	cmd.Dir = filepath.Join(work, srcName)
	cmd.Env = append(os.Environ(), "GIT_CEILING_DIRECTORIES="+ceiling,
		// An empty Zig cache is required, otherwise --system can crash.
		"ZIG_GLOBAL_CACHE_DIR="+filepath.Join(work, "zig-cache"))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd
}

// resolvePrefix returns prefix as an absolute path without links in its parent folders. Zig breaks on a build
// folder below a link, such as the temporary folder of macOS.
func resolvePrefix(prefix string) (string, error) {
	prefix, err := filepath.Abs(prefix)
	if err != nil {
		return "", err
	}
	parent := filepath.Dir(prefix)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", err
	}
	if parent, err = filepath.EvalSymlinks(parent); err != nil {
		return "", err
	}
	return filepath.Join(parent, filepath.Base(prefix)), nil
}

// zigTargetFor returns the Zig target for target, or for this machine if target is empty. Zig then builds
// natively, except on Windows: natively it would build for msvc, but cgo links with zig cc, which uses the
// GNU ABI, so the library must match.
func zigTargetFor(target string) (string, error) {
	if target == "" {
		if runtime.GOOS != "windows" {
			return "", nil
		}
		target = runtime.GOOS + "/" + runtime.GOARCH
	}
	t, ok := zigTargets[target]
	if !ok {
		return "", errors.New("unknown target " + target)
	}
	return t, nil
}

// fetchAndUnpack downloads name, checks its SHA-256 and unpacks it into dest.
func fetchAndUnpack(name, wantSum, dest string) error {
	resp, err := http.Get(baseURL + name)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", name, resp.Status)
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dest, "dl-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(f, h), resp.Body); err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != wantSum {
		return fmt.Errorf("checksum mismatch for %s: got %s, want %s", name, got, wantSum)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return untar(f, dest)
}

func untar(r io.Reader, dest string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		target := filepath.Join(dest, filepath.FromSlash(hdr.Name))
		if !strings.HasPrefix(target, dest+string(os.PathSeparator)) {
			return fmt.Errorf("unsafe path in archive: %s", hdr.Name)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(target, 0o755)
		case tar.TypeReg:
			err = writeFile(target, tr, os.FileMode(hdr.Mode)&0o755|0o600)
		}
		if err != nil {
			return err
		}
	}
}

func writeFile(path string, r io.Reader, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
