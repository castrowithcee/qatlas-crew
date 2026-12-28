package server

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/extprogram"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/sentinel"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// serveNode replaces the download of Node.js by a script of this version from a server of the test.
func serveNode(t *testing.T, version string) {
	t.Helper()
	script := []byte("#!/bin/sh\necho v" + version + "\n")
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	w := tar.NewWriter(z)
	err := w.WriteHeader(&tar.Header{Name: "node-v" + version + "/node", Mode: 0o755, Size: int64(len(script))})
	if err == nil {
		_, err = w.Write(script)
	}
	if err := errors.Join(err, w.Close(), z.Close()); err != nil {
		t.Fatal(err)
	}
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(buf.Bytes())
	}))
	t.Cleanup(s.Close)
	sum := sha256.Sum256(buf.Bytes())
	was := sentinel.NodeRelease
	t.Cleanup(func() { sentinel.NodeRelease = was })
	sentinel.NodeRelease = sentinel.Release{Client: s.Client(), Program: extprogram.Program{Name: "node",
		Version: version, Sources: map[extprogram.Platform]extprogram.Source{{OS: runtime.GOOS, Arch: runtime.GOARCH}: {
			URL: s.URL + "/node.tar.gz", SHA256: hex.EncodeToString(sum[:]), MaxBytes: int64(buf.Len()),
			Path: "node-v" + version + "/node",
		}}}}
}

func TestSentinelDownloadsNodeOnlyWithConsent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake Node.js is a shell script")
	}
	t.Setenv("PATH", t.TempDir()) // no Node
	home := t.TempDir()
	serveNode(t, "24.0.0")
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	c := serveOn(t, newFake(), addr, l, nil, func(o *Options) { o.Environ = []string{"HOME=" + home} }).connect()

	var status api.Sentinel
	c.must(api.MethodSentinelStatus, nil, &status)
	tools := filepath.Join(home, ".qatlas", "crew", "tools")
	if r := status.Node.Release; r == nil || r.Version != "24.0.0" || r.Dir != "~/.qatlas/crew/tools" {
		t.Fatalf("offer %+v", r)
	}
	for _, p := range []api.SentinelNodeConsent{{}, {Version: "1.0.0"}} {
		var refused *proto.Error
		if err := c.call(api.MethodSentinelNodeDownload, p, nil); !errors.As(err, &refused) {
			t.Errorf("%+v: %v", p, err)
		}
	}
	if _, err := os.Stat(tools); !os.IsNotExist(err) {
		t.Fatal("something was stored without consent")
	}

	var d api.SentinelDownload
	c.must(api.MethodSentinelNodeDownload, api.SentinelNodeConsent{Version: "24.0.0"}, &d)
	testutil.Wait(10*time.Second, func() bool {
		d = api.SentinelDownload{}
		c.must(api.MethodSentinelNodeRead, nil, &d)
		return !d.Running
	})
	status = api.Sentinel{}
	c.must(api.MethodSentinelStatus, nil, &status)
	if d.Running || d.Problem != "" || !status.Node.Own || status.Node.Version != "v24.0.0" || status.Node.Download != nil {
		t.Errorf("download %+v, node %+v", d, status.Node)
	}

	// With Sentinel on, a newer version replaces it on its own.
	var files api.IntegrationFiles
	c.must(api.MethodSentinelEnable, nil, &files)
	serveNode(t, "26.0.0")
	if !testutil.Wait(10*time.Second, func() bool {
		status = api.Sentinel{}
		c.must(api.MethodSentinelStatus, nil, &status)
		return status.Node.Version == "v26.0.0"
	}) {
		t.Errorf("not renewed: %+v %+v", status.Node, status.Node.Download)
	}
}
