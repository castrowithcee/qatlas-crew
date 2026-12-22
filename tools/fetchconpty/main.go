// Command fetchconpty downloads Microsoft's ConPTY package, verifies its
// checksum and those of the files that qcrew bundles on Windows, and places
// them into internal/pty/conptybin/<GOARCH>, from where the Windows program
// embeds them. It downloads nothing if they are there.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"

	"github.com/castrowithcee/qatlas-crew/internal/pty/conptyfiles"
)

const (
	pkgURL = "https://github.com/microsoft/terminal/releases/download/v1.24.11911.0/" +
		"Microsoft.Windows.Console.ConPTY.1.24.260710001.nupkg"
	pkgSum = "9382ad7becb7e4d84e300578d8e4f4df28f43d979d9055d978c42913c47e0e9d"
)

func main() {
	if err := run(filepath.Join("internal", "pty", "conptybin")); err != nil {
		fmt.Fprintln(os.Stderr, "fetchconpty:", err)
		os.Exit(1)
	}
}

func run(root string) error {
	if complete(root) {
		return nil
	}
	pkg, err := download()
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(bytes.NewReader(pkg), int64(len(pkg)))
	if err != nil {
		return err
	}
	for _, arch := range arches() {
		for _, f := range conptyfiles.Runtime[arch] {
			if err := extract(zr, f, filepath.Join(root, arch, filepath.FromSlash(f.Path))); err != nil {
				return err
			}
		}
	}
	return nil
}

func arches() []string {
	var out []string
	for a := range conptyfiles.Runtime {
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}

// complete reports whether every file is in place with its checksum.
func complete(root string) bool {
	for _, arch := range arches() {
		for _, f := range conptyfiles.Runtime[arch] {
			if conptyfiles.CheckFile(filepath.Join(root, arch, filepath.FromSlash(f.Path)), f.SHA256) != nil {
				return false
			}
		}
	}
	return true
}

func download() ([]byte, error) {
	resp, err := http.Get(pkgURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s", pkgURL, resp.Status)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if got := sum(b); got != pkgSum {
		return nil, fmt.Errorf("checksum mismatch for the ConPTY package: got %s, want %s", got, pkgSum)
	}
	return b, nil
}

// extract writes the package file f to dest after checking its checksum.
func extract(zr *zip.Reader, f conptyfiles.File, dest string) error {
	zf, err := zr.Open(f.Source)
	if err != nil {
		return fmt.Errorf("%s in the ConPTY package: %w", f.Source, err)
	}
	defer zf.Close()
	b, err := io.ReadAll(zf)
	if err != nil {
		return err
	}
	if got := sum(b); got != f.SHA256 {
		return fmt.Errorf("checksum mismatch for %s: got %s, want %s", f.Source, got, f.SHA256)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dest, b, 0o755)
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
