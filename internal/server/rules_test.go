package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func TestRulesAreFetchedAsTheSettingsSay(t *testing.T) {
	var first, second atomic.Int32
	web := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/second/") {
			second.Add(1)
		} else {
			first.Add(1)
		}
		http.NotFound(w, r)
	}))
	defer web.Close()
	file := filepath.Join(t.TempDir(), "config.yaml")
	write := func(rest string) {
		t.Helper()
		if err := os.WriteFile(file, []byte("format: 1\n"+rest), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("agent_rules_url: " + web.URL + "/first\n")
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	s := serveOn(t, newFake(), addr, l, nil, func(o *Options) {
		o.ConfigFile, o.RuleClient, o.RuleEvery = file, web.Client(), 10*time.Millisecond
	})
	// It goes on after a failure and warns once.
	testutil.WaitFor(t, time.Minute, "repeated fetches", func() bool { return first.Load() >= 3 })
	if n := strings.Count(s.log.String(), "agent rules could not"); n != 1 {
		t.Errorf("%d warnings", n)
	}
	c := s.connect()
	write("agent_rules_url: " + web.URL + "/second\n")
	c.must(api.MethodConfigReload, nil, nil)
	testutil.WaitFor(t, time.Minute, "the other source", func() bool { return second.Load() > 0 })
	write("agent_rules_update: false\n")
	c.must(api.MethodConfigReload, nil, nil)
	if got := s.rulesURL(); got != "" {
		t.Errorf("still fetching from %q", got)
	}
}
