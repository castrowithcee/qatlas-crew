package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReloadTakesOwnRulesAndDropsThem(t *testing.T) {
	dir := t.TempDir()
	cat, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	claude := func() RuleInfo { return ruleOf(t, cat, "claude") }
	path := filepath.Join(dir, "claude.toml")
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		cat.Reload()
	}

	before := cat.changes.Load()
	write("id = \"claude\"\n[[rules]]\nid = \"mine\"\nstate = \"blocked\"\ncontains = [\"stop\"]\n")
	if got := claude(); got.Source.Kind != "override" || got.Source.Path != path || got.Warning != "" {
		t.Errorf("own rules: %+v", got)
	}
	if ex := cat.Evaluate("claude", Input{Screen: "Stop"}); ex.State != Blocked || cat.changes.Load() == before {
		t.Errorf("own rules are not in use: %+v", ex)
	}
	write("nonsense")
	if got := claude(); got.Source.Kind != "bundled" || got.Warning == "" {
		t.Errorf("broken file: %+v", got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	cat.Reload()
	if got := claude(); got.Source.Kind != "bundled" || got.Warning != "" || got.Version == "" {
		t.Errorf("without the file: %+v", got)
	}
}

func ruleOf(t *testing.T, cat *Catalog, agent string) RuleInfo {
	t.Helper()
	for _, r := range cat.Rules() {
		if r.Agent == agent {
			return r
		}
	}
	t.Fatalf("no rules for %s", agent)
	return RuleInfo{}
}
