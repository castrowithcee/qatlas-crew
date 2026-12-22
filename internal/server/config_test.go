package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

func TestConfigReload(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.yaml")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("format: 1\nscrollback_lines: 500\n")
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	s := serveOn(t, newFake(), addr, l, nil, func(o *Options) { o.ConfigFile = file })
	c := s.connect()
	reload := func() []string {
		t.Helper()
		var out api.ConfigReloaded
		c.must(api.MethodConfigReload, nil, &out)
		return out.Problems
	}
	if got := s.scrollbackLines(); got != 500 {
		t.Errorf("at start %d lines", got)
	}
	write("format: 1\nscrollback_lines: 900\n")
	if got := reload(); len(got) != 0 || s.scrollbackLines() != 900 {
		t.Errorf("after reload %d lines, problems %v", s.scrollbackLines(), got)
	}
	write("format: 1\nscrollback_lines: 1\n")
	if got := reload(); len(got) != 1 || !strings.HasPrefix(got[0], "config.yaml:2: ") {
		t.Errorf("problems %v", got)
	}
}
