package conptyfiles

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"github.com/castrowithcee/qatlas-kit/filelock"
	"github.com/castrowithcee/qatlas-kit/fileretry"
)

// CacheDir is the folder below cache for exactly these files, so that program
// versions with different runtimes work side by side.
func CacheDir(cache string, files []File) string {
	h := sha256.New()
	for _, f := range files {
		fmt.Fprintf(h, "%s %s\n", f.SHA256, f.Path)
	}
	return filepath.Join(cache, fmt.Sprintf("conpty-%x", h.Sum(nil)[:8]))
}

// Unpack writes files from src into the absolute folder dir. A file that
// already matches is never touched, because Windows cannot replace a loaded
// DLL. A lock file next to dir makes processes unpack one after the other:
// on Windows they would deny each other access to the same file.
func Unpack(src fs.FS, dir string, files []File) error {
	if !filepath.IsAbs(dir) {
		return fmt.Errorf("conpty: directory %q is not absolute", dir)
	}
	if len(files) == 0 {
		return fmt.Errorf("conpty: no bundled ConPTY for this architecture")
	}
	if err := privateDir(dir); err != nil {
		return err
	}
	if _, err := Verify(dir, files); err == nil {
		return nil
	}
	lock, err := os.OpenFile(dir+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close() // releases the lock
	if err := filelock.Lock(lock); err != nil {
		return err
	}
	for _, f := range files {
		if err := unpackFile(src, dir, f); err != nil {
			return err
		}
	}
	return nil
}

func unpackFile(src fs.FS, dir string, f File) error {
	dest := filepath.Join(dir, filepath.FromSlash(f.Path))
	if err := privateDir(filepath.Dir(dest)); err != nil {
		return err
	}
	if CheckFile(dest, f.SHA256) == nil {
		return nil
	}
	b, err := fs.ReadFile(src, f.Path)
	if err != nil {
		return err
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(b)); got != f.SHA256 {
		return fmt.Errorf("conpty: source %s has checksum %s, want %s", f.Path, got, f.SHA256)
	}
	return replaceFile(dest, b)
}

// replaceFile puts b at dest through a temporary file, so that no process sees
// half of it.
func replaceFile(dest string, b []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // fails harmlessly after the rename
	_, err = tmp.Write(b)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o700); err != nil {
		return err
	}
	// Windows refuses to replace a file that a reader or virus scanner holds.
	return fileretry.Do(func() error { return os.Rename(tmp.Name(), dest) },
		fileretry.Options{Transient: fileretry.Transient})
}

// privateDir creates dir for the current user only and rejects a link in its
// place.
func privateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return fmt.Errorf("conpty: %s is not a directory", dir)
	}
	if runtime.GOOS == "windows" {
		return nil
	}
	return os.Chmod(dir, 0o700)
}
