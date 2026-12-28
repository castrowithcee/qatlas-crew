package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

type file struct {
	name, text string
	mode       int64
	link       string
}

func targz(t *testing.T, files ...file) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	tw := tar.NewWriter(zw)
	for _, f := range files {
		h := &tar.Header{Name: f.name, Mode: f.mode, Size: int64(len(f.text)), Typeflag: tar.TypeReg}
		if f.link != "" {
			h.Typeflag, h.Linkname = tar.TypeSymlink, f.link
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(f.text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func write(t *testing.T, name, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

const patch = `diff --git a/a.txt b/a.txt
--- a/a.txt
+++ b/a.txt
@@ -1 +1 @@
-one
+two
`

// fixture builds a third_party folder that matches its originals, served locally.
func fixture(t *testing.T) (dir string, o origins, server *httptest.Server) {
	t.Helper()
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	files := map[string][]byte{
		"/lib.tgz": targz(t, file{name: "lib/a.txt", text: "one\n", mode: 0o644}),
		"/pkg.tgz": targz(t, file{name: "package/dist/c.js", text: "c\n", mode: 0o755}),
	}
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(files[r.URL.Path])
	}))
	t.Cleanup(server.Close)

	upstream := t.TempDir()
	write(t, filepath.Join(upstream, "dist", "c.js"), "c\n")
	write(t, filepath.Join(upstream, "src.ts"), "src\n")
	var commit, id string
	for _, args := range [][]string{
		{"init", "-q"}, {"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", "x"},
		{"rev-parse", "HEAD"}, {"rev-parse", "HEAD^{tree}"},
	} {
		out, err := git(upstream, args...)
		if err != nil {
			t.Fatal(err)
		}
		commit, id = id, strings.TrimSpace(out)
	}

	sum := func(p string) archive {
		return archive{URL: server.URL + p, SHA256: fmt.Sprintf("%x", sha256.Sum256(files[p]))}
	}
	lib := sum("/lib.tgz")
	lib.Folder, lib.Patches = "lib", "patches/lib"
	o.Libghostty.Archives = []archive{lib}
	o.SafetyNet = safetyNet{Folder: "net", Repository: upstream, Commit: commit, Tree: id, Package: sum("/pkg.tgz")}

	dir = t.TempDir()
	save(t, dir, o)
	write(t, filepath.Join(dir, "README.md"), "")
	write(t, filepath.Join(dir, embedFile), "")
	write(t, filepath.Join(dir, "patches", "lib", "0001.patch"), patch)
	write(t, filepath.Join(dir, "lib", "a.txt"), "two\n")
	write(t, filepath.Join(dir, "net", "dist", "c.js"), "c\n")
	write(t, filepath.Join(dir, "net", "src.ts"), "src\n")
	return dir, o, server
}

func save(t *testing.T, dir string, o origins) {
	t.Helper()
	b, err := json.Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, originsFile), string(b))
}

func check(t *testing.T, dir string, code int, want ...string) error {
	t.Helper()
	diffs, err := run(dir)
	if got := exitCode(diffs, err); got != code {
		t.Fatalf("exit code %d, want %d: %v %v", got, code, diffs, err)
	}
	if !slices.Equal(diffs, want) {
		t.Errorf("differences:\n%q\nwant:\n%q", diffs, want)
	}
	return err
}

func TestEqual(t *testing.T) {
	dir, _, _ := fixture(t)
	check(t, dir, 0)
}

func TestDifferences(t *testing.T) {
	dir, _, _ := fixture(t)
	write(t, filepath.Join(dir, "lib", "a.txt"), "three\n")
	write(t, filepath.Join(dir, "net", "dist", "c.js"), "d\n")
	write(t, filepath.Join(dir, "net", "new"), "")
	write(t, filepath.Join(dir, "stray"), "")
	write(t, filepath.Join(dir, "patches", "other"), "")
	if err := os.Remove(filepath.Join(dir, "net", "src.ts")); err != nil {
		t.Fatal(err)
	}
	check(t, dir, 1,
		"extra: third_party/patches/other",
		"extra: third_party/stray",
		"changed: third_party/lib/a.txt",
		"changed: third_party/net/dist/c.js",
		"extra: third_party/net/new",
		"missing: third_party/net/src.ts",
		"changed: third_party/net/dist/c.js (npm package)")
}

func TestModeAndLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no permission to execute and links need a privilege")
	}
	dir, _, _ := fixture(t)
	if err := os.Chmod(filepath.Join(dir, "net", "src.ts"), 0o755); err != nil {
		t.Fatal(err)
	}
	a := filepath.Join(dir, "lib", "a.txt")
	if err := os.Remove(a); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("two\n", a); err != nil {
		t.Fatal(err)
	}
	// The blob of a link is its target, so only the mode tells them apart.
	check(t, dir, 1,
		"mode changed: third_party/lib/a.txt is 120000, the original 100644",
		"mode changed: third_party/net/src.ts is 100755, the original 100644")
}

func TestPatchThatDoesNotApply(t *testing.T) {
	dir, _, _ := fixture(t)
	write(t, filepath.Join(dir, "patches", "lib", "0002.patch"), patch)
	diffs, err := run(dir)
	if exitCode(diffs, err) != 1 || len(diffs) != 1 || !strings.Contains(diffs[0], "patches/lib/0002.patch") {
		t.Fatalf("got %q, %v", diffs, err)
	}
}

func TestWrongChecksum(t *testing.T) {
	dir, o, _ := fixture(t)
	o.Libghostty.Archives[0].SHA256 = strings.Repeat("0", 64)
	save(t, dir, o)
	if err := check(t, dir, 3); !strings.Contains(err.Error(), "checksum") {
		t.Error(err)
	}
}

func TestNoNetwork(t *testing.T) {
	dir, o, server := fixture(t)
	server.Close()
	check(t, dir, 2)
	o.Libghostty.Archives = []archive{{Folder: "lib", URL: server.URL}}
	o.SafetyNet.Repository = filepath.Join(t.TempDir(), "none")
	if _, err := gitTree(filepath.Join(t.TempDir(), "git"), o.SafetyNet); exitCode(nil, err) != 2 {
		t.Errorf("fetch: %v", err)
	}
}

func TestArchiveStaysInItsFolder(t *testing.T) {
	cases := map[string][]file{
		"a path upwards":        {{name: "top/../../evil", text: "x"}},
		"an absolute path":      {{name: "/evil", text: "x"}},
		"a file through a link": {{name: "top/out", link: ".."}, {name: "top/out/evil", text: "x"}},
	}
	for what, files := range cases {
		if what == "a file through a link" && runtime.GOOS == "windows" {
			continue
		}
		parent := t.TempDir()
		if err := unpack(targz(t, files...), filepath.Join(parent, "in")); err == nil {
			t.Errorf("%s is unpacked", what)
		}
		if _, err := os.Lstat(filepath.Join(parent, "evil")); err == nil {
			t.Errorf("%s writes outside", what)
		}
	}
}

// buildvt names the release it builds in its own constant.
func TestVersionOfBuild(t *testing.T) {
	o, err := readOrigins(filepath.Join("..", "..", "third_party", originsFile))
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join("..", "buildvt", "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `const version = "`+o.Libghostty.Version+`"`) {
		t.Errorf("buildvt does not build version %s of %s", o.Libghostty.Version, originsFile)
	}
}
