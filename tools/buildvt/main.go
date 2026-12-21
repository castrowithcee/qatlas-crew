// Command buildvt downloads libghostty-vt, verifies its checksums and builds it
// with Zig into build/libghostty-vt, the prefix the cgo bindings link against.
package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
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
	stampFmt = ".built-" + version + "-p1"
)

func main() {
	if err := run("build"); err != nil {
		fmt.Fprintln(os.Stderr, "buildvt:", err)
		os.Exit(1)
	}
}

func run(root string) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	prefix := filepath.Join(root, "libghostty-vt")
	stamp := filepath.Join(prefix, stampFmt)
	if _, err := os.Stat(stamp); err == nil {
		return nil
	}
	// A fresh prefix drops the stamp of an older build.
	work := filepath.Join(root, "vt-work")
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
	// An empty Zig cache is required, otherwise --system can crash.
	cache := filepath.Join(work, "zig-cache")
	args := []string{"build", "--prefix", prefix,
		"--system", filepath.Join(work, srcName+"-deps"),
		"-Doptimize=ReleaseFast", "-Dcpu=baseline"}
	if t := zigTarget(); t != "" {
		args = append(args, "-Dtarget="+t)
	}
	cmd := exec.Command("zig", args...)
	cmd.Dir = filepath.Join(work, srcName)
	cmd.Env = append(os.Environ(), "ZIG_GLOBAL_CACHE_DIR="+cache)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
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

// zigTarget returns the Zig target override, if any. Zig builds natively for msvc on Windows, but cgo links
// with zig cc, which uses the GNU ABI, so the library must match.
func zigTarget() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
	if arch == "" {
		return ""
	}
	return arch + "-windows-gnu"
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
