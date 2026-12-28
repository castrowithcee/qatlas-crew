package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// The switch belongs to the home of the agents, not to that of the process that runs the server in a test.
func TestSentinelStaysInTheHomeOfTheAgents(t *testing.T) {
	process, home := t.TempDir(), t.TempDir()
	t.Setenv(store.EnvHome, process)
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	c := serveOn(t, newFake(), addr, l, nil, func(o *Options) { o.Environ = []string{"HOME=" + home} }).connect()
	var files api.IntegrationFiles
	c.must(api.MethodSentinelDisable, nil, &files)
	var status api.Sentinel
	c.must(api.MethodSentinelStatus, nil, &status)
	if status.Enabled || status.Problem != "" || len(files.Files) != 0 {
		t.Errorf("status %+v, files %v", status, files)
	}
	if _, err := os.Stat(filepath.Join(home, ".qatlas", "crew", "sentinel", "state.json")); err != nil {
		t.Error(err)
	}
	if entries, err := os.ReadDir(process); err != nil || len(entries) != 0 {
		t.Errorf("the home of the process holds %v, %v", entries, err)
	}
}
