package conptyfiles

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRuntimeTable(t *testing.T) {
	for arch, files := range Runtime {
		if len(files) == 0 || files[0].Path != "conpty.dll" {
			t.Errorf("%s: conpty.dll must come first: %v", arch, files)
		}
		for _, f := range files {
			if _, err := hex.DecodeString(f.SHA256); err != nil || len(f.SHA256) != 64 {
				t.Errorf("%s: bad checksum for %s", arch, f.Path)
			}
		}
	}
}

func TestVerify(t *testing.T) {
	dir := t.TempDir()
	put := func(name, body string) File {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		h := sha256.Sum256([]byte(body))
		return File{Path: name, SHA256: hex.EncodeToString(h[:])}
	}
	files := []File{put("conpty.dll", "dll"), put("x64/OpenConsole.exe", "host")}
	if dll, err := Verify(dir, files); err != nil || dll != filepath.Join(dir, "conpty.dll") {
		t.Fatalf("complete runtime: %q, %v", dll, err)
	}
	for name, bad := range map[string][]File{
		"wrong checksum": {files[0], {Path: files[1].Path, SHA256: files[0].SHA256}},
		"missing file":   {files[0], {Path: "arm64/OpenConsole.exe", SHA256: files[1].SHA256}},
		"no files":       nil,
	} {
		if _, err := Verify(dir, bad); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	rel, _ := filepath.Rel(mustGetwd(t), dir)
	if _, err := Verify(rel, files); err == nil || !strings.Contains(err.Error(), "not absolute") {
		t.Errorf("relative directory: %v", err)
	}
	link := filepath.Join(dir, "link.dll")
	if err := os.Symlink(filepath.Join(dir, "conpty.dll"), link); err == nil {
		if err := CheckFile(link, files[0].SHA256); err == nil {
			t.Error("a link was accepted")
		}
	}
}

func mustGetwd(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return wd
}
