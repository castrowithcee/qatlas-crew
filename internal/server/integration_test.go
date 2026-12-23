package server

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

func TestIntegrations(t *testing.T) {
	home := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	s := serveOn(t, newFake(), addr, l, nil, func(o *Options) { o.Environ = []string{"HOME=" + home} })
	c := s.connect()
	list := func() api.Integration {
		var res api.Integrations
		c.must(api.MethodIntegrationList, nil, &res)
		return res.Integrations[0]
	}
	if got := list(); got.ID != "claude" || got.State != api.IntegrationNotFound ||
		got.Dir != filepath.Join(home, ".claude") {
		t.Fatalf("list %+v", got)
	}

	var plan, done api.IntegrationFiles
	c.must(api.MethodIntegrationPreview, api.IntegrationPlan{ID: "claude"}, &plan)
	if _, err := os.Stat(filepath.Join(home, ".claude", "settings.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the preview wrote: %v", err)
	}
	c.must(api.MethodIntegrationInstall, api.IntegrationRef{ID: "claude"}, &done)
	if len(done.Files) == 0 || len(done.Files) != len(plan.Files) || list().State != api.IntegrationInstalled {
		t.Errorf("planned %v, did %v", plan.Files, done.Files)
	}
	c.must(api.MethodIntegrationRemove, api.IntegrationRef{ID: "claude"}, &done)
	if got := list().State; got == api.IntegrationInstalled {
		t.Errorf("after removal %q", got)
	}

	var refused *proto.Error
	err = c.call(api.MethodIntegrationInstall, api.IntegrationRef{ID: "codex"}, nil)
	if !errors.As(err, &refused) || refused.Code != api.CodeInvalid || !strings.Contains(refused.Message, "not found") {
		t.Errorf("error %v", err)
	}
}
