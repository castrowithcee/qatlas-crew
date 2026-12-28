package doctor

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-crew/internal/agent/integration"
	"github.com/castrowithcee/qatlas-crew/internal/sentinel"
)

// quiet says whether the check has nothing to report.
func quiet(t *testing.T, d Deps) bool {
	t.Helper()
	got := run(t, d, "sentinel")
	return len(got) == 1 && got[0].Severity == kit.SeverityOK
}

// sentinelDeps looks at a temporary home with a settings file of Claude Code, and finds no Node.
func sentinelDeps(t *testing.T) (Deps, string) {
	t.Helper()
	d := testDeps(t)
	t.Setenv("PATH", t.TempDir()) // no Node
	home := t.TempDir()
	settings := filepath.Join(home, ".claude", "settings.json")
	write(t, settings, "{}\n", 0o600)
	d.Environ = []string{"HOME=" + home, "USERPROFILE=" + home}
	return d, settings
}

func TestSentinelLeftHook(t *testing.T) {
	d, _ := sentinelDeps(t)
	if !quiet(t, d) {
		t.Fatal("off: a finding")
	}
	env := integration.FromEnviron(runtime.GOOS, d.Environ)
	if _, err := integration.SetGuards(env, sentinel.Guard, false); err != nil {
		t.Fatal(err)
	}
	left := one(t, d, "sentinel", kit.SeverityWarning)
	if left.Repair == nil || left.Repair.Run(context.Background()) != nil {
		t.Fatalf("left hook: %+v", left)
	}
	if !quiet(t, d) {
		t.Fatal("after the repair: a finding")
	}
}

func TestSentinelOnWithoutNodeAndHook(t *testing.T) {
	d, settings := sentinelDeps(t)
	state := filepath.Join(d.Layout.Sentinel(), "state.json")
	write(t, state, `{"format": 1, "data": {"enabled": true}}`, 0o600)
	if on, err := sentinel.Enabled(d.Layout); err != nil || !on {
		t.Fatalf("switch: %v %v", on, err)
	}
	got := run(t, d, "sentinel")
	if len(got) != 2 || got[0].ID != "sentinel.node" || got[1].Severity != kit.SeverityError {
		t.Fatalf("on without Node and hook: %+v", got)
	}
	if err := got[1].Repair.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(settings)
	if err != nil || !strings.Contains(string(data), "PreToolUse") || len(run(t, d, "sentinel")) != 1 {
		t.Errorf("repair of the hook: %s %v", data, err)
	}

	write(t, state, `{"format": 99}`, 0o600)
	if f := one(t, d, "sentinel", kit.SeverityError); !strings.Contains(f.NextStep, "qcrew sentinel off") {
		t.Errorf("unreadable switch: %+v", f)
	}
}

func TestSentinelOffersNodeAsAnInformedRepair(t *testing.T) {
	d, _ := sentinelDeps(t)
	write(t, filepath.Join(d.Layout.Sentinel(), "state.json"), `{"format": 1, "data": {"enabled": true}}`, 0o600)
	offer, ok := sentinel.NodeOffer(d.Layout)
	if !ok {
		t.Skip("no download for this system")
	}
	node := run(t, d, "sentinel")[0]
	if node.Repair == nil {
		t.Fatalf("no repair: %+v", node)
	}
	for _, want := range []string{offer.Version, " MB ", "nodejs.org", "tools"} {
		if !strings.Contains(node.Repair.Summary, want) {
			t.Errorf("the summary %q does not name %q", node.Repair.Summary, want)
		}
	}
	d.NamedOnly = func() bool { return true }
	if node = run(t, d, "sentinel")[0]; node.Repair != nil || !strings.Contains(node.NextStep, "--confirm sentinel.node") {
		t.Errorf("a blanket yes: %+v", node)
	}
	if _, err := os.Stat(d.Layout.Tools()); !os.IsNotExist(err) {
		t.Error("the check stored something")
	}
}
