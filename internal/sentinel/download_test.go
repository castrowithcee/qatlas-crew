package sentinel

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/extprogram"

	"github.com/castrowithcee/qatlas-crew/internal/store"
)

func nodeName() string {
	if runtime.GOOS == "windows" {
		return "node.exe"
	}
	return "node"
}

// serveRelease replaces NodeRelease by one of this version whose node plays mode, from a server of the test.
func serveRelease(t *testing.T, version, mode string) (requests *int) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	w := tar.NewWriter(z)
	top := "node-v" + version + "/"
	for name, content := range map[string][]byte{nodeName(): program, nodeName() + ".mode": []byte(mode)} {
		err := w.WriteHeader(&tar.Header{Name: top + name, Mode: 0o755, Size: int64(len(content))})
		if err == nil {
			_, err = w.Write(content)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(w.Close(), z.Close()); err != nil {
		t.Fatal(err)
	}
	requests = new(int)
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		*requests++
		_, _ = w.Write(buf.Bytes())
	}))
	t.Cleanup(s.Close)
	sum := sha256.Sum256(buf.Bytes())
	was := NodeRelease
	t.Cleanup(func() { NodeRelease = was })
	NodeRelease = Release{Client: s.Client(), Program: extprogram.Program{Name: "node", Version: version,
		Sources: map[extprogram.Platform]extprogram.Source{{OS: runtime.GOOS, Arch: runtime.GOARCH}: {
			URL: s.URL + "/node.tar.gz", SHA256: hex.EncodeToString(sum[:]), MaxBytes: int64(buf.Len()),
			Path: top + nodeName(),
		}}}}
	return requests
}

func TestEverySystemOfCrewHasADownload(t *testing.T) {
	for _, os := range []string{"linux", "darwin", "windows"} {
		for _, arch := range []string{"amd64", "arm64"} {
			s := NodeRelease.Sources[extprogram.Platform{OS: os, Arch: arch}]
			if !strings.Contains(s.URL, "/v"+NodeRelease.Version+"/") || len(s.SHA256) != 64 || s.MaxBytes <= 0 {
				t.Errorf("%s/%s: %+v", os, arch, s)
			}
		}
	}
}

func TestNodeInPathWinsElseTheDownloadedOne(t *testing.T) {
	l := store.Layout{Root: t.TempDir()}
	serveRelease(t, "26.0.0", "current")
	useFakeNode(t, "old")
	if n := FindNode(t.Context(), l); !errors.Is(n.Err, ErrNodeTooOld) {
		t.Fatalf("before the download: %+v", n)
	}
	if _, err := os.Stat(l.Tools()); !os.IsNotExist(err) {
		t.Fatal("looking made the folder of tools")
	}
	var done int64
	if _, err := DownloadNode(t.Context(), l, func(d, _ int64) { done = d }); err != nil || done == 0 {
		t.Fatal(done, err)
	}
	n := FindNode(t.Context(), l)
	if n.Err != nil || !n.Own || !strings.HasPrefix(n.Path, l.Tools()) {
		t.Fatalf("with an old one in PATH: %+v", n)
	}
	useFakeNode(t, "current")
	if n := FindNode(t.Context(), l); n.Err != nil || n.Own {
		t.Fatalf("with a current one in PATH: %+v", n)
	}
}

// The hook takes the downloaded Node where that in PATH cannot, and remembers it.
func TestHookFallsBackToTheDownloadedNode(t *testing.T) {
	l := store.Layout{Root: t.TempDir()}
	serveRelease(t, "26.0.0", "allow-nothing")
	useFakeNode(t, "old")
	if _, err := DownloadNode(t.Context(), l, nil); err == nil {
		t.Fatal("kept a Node that reports no version")
	}
	serveRelease(t, "26.0.0", "current")
	if _, err := DownloadNode(t.Context(), l, nil); err != nil {
		t.Fatal(err)
	}
	dir, err := ownDir(l)
	if err != nil {
		t.Fatal(err)
	}
	nodes := lookNode(l)
	if len(nodes) != 2 {
		t.Fatalf("nodes %v", nodes)
	}
	for i := range 2 {
		if skipped(dir, nodes[0]) != (i > 0) {
			t.Fatalf("call %d: the mark is wrong", i)
		}
		// "current" prints its version, which is no answer of the check: it ran, which is what counts.
		_, err := tryNodes(context.Background(), hosts["claude"], dir, lookNode(l), strings.NewReader("{}"), nodeEnv(), "hook")
		if err == nil || !strings.Contains(err.Error(), "not understood") {
			t.Fatal(err)
		}
	}
}

func TestDownloadFailuresLeaveNothing(t *testing.T) {
	useFakeNode(t, "old")
	for name, c := range map[string]struct {
		change func(*extprogram.Source)
		want   error
		says   string
	}{
		"wrong checksum": {func(s *extprogram.Source) { s.SHA256 = strings.Repeat("0", 64) },
			extprogram.ErrChecksum, "checksum"},
		"no network": {func(s *extprogram.Source) { s.URL = "https://127.0.0.1:1/node.tar.gz" },
			extprogram.ErrNetwork, "network"},
		"does not start": {nil, ErrNodeBroken, "was removed"},
	} {
		l := store.Layout{Root: t.TempDir()}
		serveRelease(t, "26.0.0", "crash")
		key := extprogram.Platform{OS: runtime.GOOS, Arch: runtime.GOARCH}
		if s := NodeRelease.Sources[key]; c.change != nil {
			c.change(&s)
			NodeRelease.Sources[key] = s
		}
		_, err := DownloadNode(t.Context(), l, nil)
		if !errors.Is(err, c.want) || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v", name, err)
		}
		if left := downloadedNodes(l); len(left) != 0 {
			t.Errorf("%s: left %v", name, left)
		}
	}
	NodeRelease.Sources = nil
	_, err := DownloadNode(t.Context(), store.Layout{Root: t.TempDir()}, nil)
	if _, ok := NodeOffer(store.Layout{}); ok || !errors.Is(err, extprogram.ErrPlatform) {
		t.Errorf("unknown system: %v %v", ok, err)
	}
}

func TestNewerVersionReplacesTheDownloadedOne(t *testing.T) {
	l := store.Layout{Root: t.TempDir()}
	useFakeNode(t, "old")
	serveRelease(t, "24.0.0", "current")
	if RenewalDue(t.Context(), l) {
		t.Fatal("due without an earlier download")
	}
	old, err := DownloadNode(t.Context(), l, nil)
	if err != nil {
		t.Fatal(err)
	}
	if RenewalDue(t.Context(), l) {
		t.Fatal("due with the current version")
	}
	serveRelease(t, "26.0.0", "crash")
	if !RenewalDue(t.Context(), l) {
		t.Fatal("not due")
	}
	if _, err := DownloadNode(t.Context(), l, nil); err == nil {
		t.Fatal("took a Node that does not start")
	}
	if n := FindNode(t.Context(), l); n.Err != nil || n.Path != old.Path {
		t.Fatalf("the old one has to go on: %+v", n)
	}
	requests := serveRelease(t, "26.0.0", "current")
	useFakeNode(t, "current")
	if RenewalDue(t.Context(), l) {
		t.Fatal("due although the one in PATH is used")
	}
	useFakeNode(t, "old")
	now, err := DownloadNode(t.Context(), l, nil)
	if err != nil || *requests != 1 {
		t.Fatal(*requests, err)
	}
	if got := downloadedNodes(l); len(got) != 1 || got[0] != now.Path {
		t.Errorf("after the update: %v", got)
	}
	if _, err := os.Stat(filepath.Dir(old.Path)); !os.IsNotExist(err) {
		t.Error("the old version is still there")
	}
}
