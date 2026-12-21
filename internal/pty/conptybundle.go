package pty

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// ConptyFile is one file of the bundled ConPTY runtime, taken from
// Microsoft's Microsoft.Windows.Console.ConPTY package.
type ConptyFile struct {
	Path   string // slash-separated, relative to the runtime directory
	Source string // path inside the package
	SHA256 string
}

// ConptyRuntime lists the bundled ConPTY runtime per GOARCH. The build tool
// fetches exactly these files, and Windows loads the runtime only if all of
// them match. conpty.dll starts OpenConsole.exe from the subdirectory named
// after the machine's architecture, so the amd64 runtime also carries the
// arm64 host for x64 programs on ARM machines.
var ConptyRuntime = map[string][]ConptyFile{
	"amd64": {
		{"conpty.dll", "runtimes/win-x64/native/conpty.dll", "39fba2713e2495117b1591ae8c32a3b904bea7aa66069cf7815e2844c76d75d8"},
		{"x64/OpenConsole.exe", "build/native/runtimes/x64/OpenConsole.exe", "b7fd936c2668b87b9ecf7b3366dc6568afc1c6f981874cba3e955a1c35cf8160"},
		{"arm64/OpenConsole.exe", "build/native/runtimes/arm64/OpenConsole.exe", "ed7622fd0d3bedc9ab9f122f5e58edf0def9e7999224f52dd395ba9f54edbe09"},
	},
	"arm64": {
		{"conpty.dll", "runtimes/win-arm64/native/conpty.dll", "db3d173640b172bafd42d5b541b638a9aeec1c7d0e40dd636bf02822a32c912c"},
		{"arm64/OpenConsole.exe", "build/native/runtimes/arm64/OpenConsole.exe", "ed7622fd0d3bedc9ab9f122f5e58edf0def9e7999224f52dd395ba9f54edbe09"},
	},
}

// verifyConpty checks that the absolute directory dir holds files as
// regular files with their checksums, and returns the path of conpty.dll.
func verifyConpty(dir string, files []ConptyFile) (string, error) {
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("pty: ConPTY directory %q is not absolute", dir)
	}
	if len(files) == 0 {
		return "", fmt.Errorf("pty: no bundled ConPTY for this architecture")
	}
	for _, f := range files {
		if err := CheckFile(filepath.Join(dir, filepath.FromSlash(f.Path)), f.SHA256); err != nil {
			return "", err
		}
	}
	return filepath.Join(dir, "conpty.dll"), nil
}

// CheckFile reports an error unless path is a regular file, not a link, with
// the SHA-256 sum want.
func CheckFile(path, want string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("pty: %s is not a regular file", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return fmt.Errorf("pty: %s has checksum %s, want %s", path, got, want)
	}
	return nil
}
