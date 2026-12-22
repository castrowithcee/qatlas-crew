package conptyfiles

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

func testRuntime() (fstest.MapFS, []File) {
	src := fstest.MapFS{}
	var files []File
	for name, body := range map[string]string{"conpty.dll": "dll", "x64/OpenConsole.exe": "host"} {
		src[name] = &fstest.MapFile{Data: []byte(body)}
		files = append(files, File{Path: name, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(body)))})
	}
	return src, files
}

// names lists all files below dir, temporary ones included.
func names(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() {
			out = append(out, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestUnpack(t *testing.T) {
	src, files := testRuntime()
	dir := CacheDir(t.TempDir(), files)
	if err := Unpack(src, dir, files); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(dir, files); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(dir); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o700 {
		t.Fatalf("folder: %v, %v", fi, err)
	}

	kept := filepath.Join(dir, "conpty.dll")
	old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(kept, old, old); err != nil {
		t.Fatal(err)
	}
	damaged := filepath.Join(dir, "x64", "OpenConsole.exe")
	if err := os.WriteFile(damaged, []byte("hos"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Unpack(src, dir, files); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(dir, files); err != nil {
		t.Fatalf("damaged file not replaced: %v", err)
	}
	if fi, err := os.Stat(kept); err != nil || !fi.ModTime().Equal(old) {
		t.Fatalf("matching file was written again: %v, %v", fi.ModTime(), err)
	}
	if got := names(t, dir); len(got) != len(files) {
		t.Fatalf("files left: %v", got)
	}
}

func TestUnpackInParallel(t *testing.T) {
	src, files := testRuntime()
	dir := CacheDir(t.TempDir(), files)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if err := Unpack(src, dir, files); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if _, err := Verify(dir, files); err != nil {
		t.Fatal(err)
	}
	if got := names(t, dir); len(got) != len(files) {
		t.Fatalf("files left: %v", got)
	}
}

func TestUnpackRejects(t *testing.T) {
	src, files := testRuntime()
	for _, f := range files {
		src[f.Path] = &fstest.MapFile{Data: []byte("not the runtime")}
	}
	dir := CacheDir(t.TempDir(), files)
	if err := Unpack(src, dir, files); err == nil {
		t.Error("wrong content in the source accepted")
	}
	if got := names(t, dir); len(got) != 0 {
		t.Errorf("wrong content written: %v", got)
	}

	src, files = testRuntime()
	if err := Unpack(src, "relative", files); err == nil {
		t.Error("relative directory accepted")
	}
	if err := Unpack(src, t.TempDir(), nil); err == nil {
		t.Error("empty runtime accepted")
	}
	link := filepath.Join(t.TempDir(), "link")
	target := t.TempDir()
	if err := os.Symlink(target, link); err == nil {
		if err := Unpack(src, link, files); err == nil || len(names(t, target)) != 0 {
			t.Errorf("a linked directory was accepted: %v", err)
		}
	}
}

func TestCacheDirFollowsContent(t *testing.T) {
	_, files := testRuntime()
	other := append([]File{{Path: files[0].Path, SHA256: files[1].SHA256}}, files[1:]...)
	if CacheDir("c", files) == CacheDir("c", other) {
		t.Fatal("different files share a folder")
	}
}
