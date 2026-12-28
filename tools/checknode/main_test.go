package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/extprogram"
)

func TestCheck(t *testing.T) {
	sum := strings.Repeat("a", 64)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/SHASUMS256.txt":
			_, _ = w.Write([]byte(sum + "  node.tar.gz\n"))
		case "/v1/node.tar.gz":
			w.Header().Set("Content-Length", "7")
		default:
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	program := func(url, sum string, size int64) extprogram.Program {
		return extprogram.Program{Sources: map[extprogram.Platform]extprogram.Source{
			{OS: "linux", Arch: "amd64"}: {URL: s.URL + url, SHA256: sum, MaxBytes: size},
		}}
	}
	for name, c := range map[string]struct {
		p     extprogram.Program
		diffs int
		fails bool
	}{
		"equal":      {program("/v1/node.tar.gz", sum, 7), 0, false},
		"both wrong": {program("/v1/node.tar.gz", strings.Repeat("b", 64), 8), 2, false},
		"not there":  {program("/v2/node.tar.gz", sum, 7), 0, true},
	} {
		diffs, err := check(t.Context(), s.Client(), c.p)
		if len(diffs) != c.diffs || errors.Is(err, errLoad) != c.fails {
			t.Errorf("%s: %v %v", name, diffs, err)
		}
	}
}
