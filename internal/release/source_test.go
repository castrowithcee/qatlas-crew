//go:build !qcrew_update_test

package release

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/releasebuild"
)

func readRepoFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n") // as git checks it out on Windows
}

// The program of a normal build trusts the real repository and key, whatever its environment says.
func TestSourceIsBuiltIn(t *testing.T) {
	t.Setenv("QCREW_UPDATE_TEST_API", "http://127.0.0.1:1/repos/castrowithcee/qatlas-crew")
	t.Setenv("QCREW_UPDATE_TEST_KEY", "ssh-ed25519 AAAA")
	api, key := source()
	if api != "https://api.github.com/repos/castrowithcee/qatlas-crew" {
		t.Errorf("releases come from %s", api)
	}
	keys := releaseKeys(t)
	if len(keys) != 1 {
		t.Fatalf("%d release keys, the program knows one", len(keys))
	}
	if want := keys[0].Type() + " " + base64.StdEncoding.EncodeToString(keys[0].Marshal()); key != want {
		t.Errorf("the program trusts %s, releases are signed with %s", key, want)
	}
}

// The workflows build and sign with the names that the program looks for, and never with the tag of the scenario.
func TestReleaseBuildMatches(t *testing.T) {
	args := "-program " + program + " -namespace " + namespace + " -signature-asset " + signature
	build := readRepoFile(t, ".github/workflows/release-build.yml")
	if n := strings.Count(build, "cmd/releasebuild \\\n"); n == 0 || strings.Count(build, args) != n {
		t.Errorf("release-build.yml does not build every part with %s", args)
	}
	sign := readRepoFile(t, ".github/workflows/release.yml")
	for _, want := range []string{"-Y sign -f \"$key\" -n " + namespace + " checksums.txt", "signatures/" + signature} {
		if !strings.Contains(sign, want) {
			t.Errorf("release.yml does not contain %q", want)
		}
	}
	config := readRepoFile(t, "release.json")
	for name, text := range map[string]string{"release-build.yml": build, "release.yml": sign, "release.json": config} {
		if strings.Contains(text, "-tags") || strings.Contains(text, "GOFLAGS") || strings.Contains(text, "qcrew_update_test") {
			t.Errorf("%s sets build tags", name)
		}
	}

	var c struct {
		Files []struct{ Path string }
	}
	if err := json.Unmarshal([]byte(config), &c); err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, f := range c.Files {
		files = append(files, f.Path)
	}
	if !slices.Equal(files, documents) || !strings.Contains(config, "cmd/qcrew/"+path.Base(manpage)) {
		t.Errorf("a release holds %v, the program updates %v and %s", files, documents, manpage)
	}
	if got, want := archiveName("v1.2.3"), releasebuild.ArchiveName(program, "v1.2.3", runtime.GOOS, runtime.GOARCH); got != want {
		t.Errorf("archive %s, want %s", got, want)
	}
}
