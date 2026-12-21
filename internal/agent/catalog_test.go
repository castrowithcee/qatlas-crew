package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBundledFilesAreHerdrsUnchanged(t *testing.T) {
	want, err := os.ReadFile(filepath.Join("testdata", "manifests.sha256"))
	if err != nil {
		t.Fatal(err)
	}
	entries, err := bundledFS.ReadDir("manifests")
	if err != nil {
		t.Fatal(err)
	}
	sums := map[string]string{}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".toml") {
			continue
		}
		data, _ := bundledFS.ReadFile("manifests/" + e.Name())
		h := sha256.Sum256(data)
		sums[e.Name()] = hex.EncodeToString(h[:])
	}
	lines := strings.Split(strings.TrimSpace(string(want)), "\n")
	if len(lines) != 22 || len(sums) != 22 {
		t.Fatalf("%d recorded sums, %d bundled files, want 22 of each", len(lines), len(sums))
	}
	for _, l := range lines {
		sum, name, _ := strings.Cut(l, "  ")
		if sums[name] != sum {
			t.Errorf("%s differs from herdr's file", name)
		}
	}
	if _, err := os.Stat(filepath.Join("manifests", "LICENSE")); err != nil {
		t.Error("license text missing")
	}
}

func TestAllBundledFilesLoad(t *testing.T) {
	cat, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	ids := cat.IDs()
	if len(ids) != 22 {
		t.Fatalf("%d agents: %v", len(ids), ids)
	}
	for _, id := range ids {
		l, _ := cat.Lookup(id)
		if l.Source.Kind != "bundled" || l.Warning != "" || len(l.rules) != len(l.Manifest.Rules) || len(l.rules) == 0 {
			t.Errorf("%s: %+v", id, l.Source)
		}
	}
	for alias, id := range map[string]string{"claude-code": "claude", "GitHub-Copilot": "copilot", "antigravity": "agy", " Kilo Code ": "kilo", "qoder": "qodercli"} {
		if l, ok := cat.Lookup(alias); !ok || l.Manifest.ID != id {
			t.Errorf("alias %q", alias)
		}
	}
	if _, ok := cat.Lookup("bash"); ok {
		t.Error("bash is not an agent")
	}
}

// Every pattern of every file compiles, with the translation and, for the
// patterns with a word boundary, the boundary matcher.
func TestEveryPatternOfEveryFileLoads(t *testing.T) {
	cat, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	var patterns, boundary int
	var walk func(g *Gate)
	walk = func(g *Gate) {
		for _, list := range [][]string{g.Regex, g.LineRegex} {
			for _, p := range list {
				m, err := compilePattern(p)
				if err != nil {
					t.Errorf("%q: %v", p, err)
					continue
				}
				patterns++
				if m.prog != nil {
					boundary++
				}
			}
		}
		for _, sub := range [][]Gate{g.All, g.Any, g.Not} {
			for i := range sub {
				walk(&sub[i])
			}
		}
	}
	for _, id := range cat.IDs() {
		l, _ := cat.Lookup(id)
		for i := range l.Manifest.Rules {
			walk(&l.Manifest.Rules[i].Gate)
		}
	}
	// herdr's 22 files hold 127 patterns, 21 of them with a word boundary.
	if patterns != 127 || boundary != 21 {
		t.Errorf("%d patterns, %d with a boundary, want 127 and 21", patterns, boundary)
	}
}

func TestOverridesWinAndAreOptional(t *testing.T) {
	dir := t.TempDir()
	cat, err := Load(dir) // empty directory: everything bundled
	if err != nil {
		t.Fatal(err)
	}
	l, _ := cat.Lookup("claude")
	if l.Source.Kind != "bundled" {
		t.Fatalf("source %+v", l.Source)
	}
	if err := os.WriteFile(filepath.Join(dir, "claude.toml"), []byte("id = \"claude\"\n[[rules]]\nid = \"mine\"\nstate = \"blocked\"\ncontains = [\"stop\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cat, _ = Load(dir)
	l, _ = cat.Lookup("claude")
	ex := l.Explain(Input{Screen: "Stop"})
	if ex.State != Blocked || matchedID(ex) != "mine" || ex.Source.Path != filepath.Join(dir, "claude.toml") {
		t.Errorf("got %+v", ex)
	}
	other, _ := cat.Lookup("codex")
	if other.Source.Kind != "bundled" {
		t.Error("override leaked to another agent")
	}
	if _, err := Load(filepath.Join(dir, "missing")); err != nil {
		t.Errorf("missing directory: %v", err)
	}
}

// Screens against the bundled rules with the characters Go's regexp treats
// differently from Rust's regex crate.
func TestBundledRulesWithNoBreakSpaces(t *testing.T) {
	cat, _ := Load("")
	claude, _ := cat.Lookup("claude")
	for _, tc := range []struct {
		name, screen string
		state        State
		rule         string
	}{
		{"plain footer", "⏸ plan mode · esc to interrupt · x", Working, "live_turn_working"},
		{"no-break space after the hint", "⏵⏵ edits · esc to interrupt\u00a0· x", Working, "live_turn_working"},
		{"no-break space before the marker", "\u00a0\u2003⏵⏵ edits · esc to interrupt\u3000", Working, "live_turn_working"},
		{"ideographic space ends the hint", "⏵ esc to interrupt\u3000", Working, "live_turn_working"},
		{"nothing special", "just text", Idle, ""},
	} {
		ex := claude.Explain(Input{Screen: tc.screen})
		if ex.State != tc.state || matchedID(ex) != tc.rule {
			t.Errorf("%s: %s %q, want %s %q", tc.name, ex.State, matchedID(ex), tc.state, tc.rule)
		}
	}
	kimi, _ := cat.Lookup("kimi")
	if ex := kimi.Explain(Input{Screen: "kimi-code\u00a0thinking [2\u00a0agents running]"}); ex.Matched == nil {
		t.Error("kimi rule missed a screen with no-break spaces")
	}
	if ex := kimi.Explain(Input{Screen: "kimi-code\u00a0thinking\u00e9 [2 agents running]"}); ex.Matched != nil && strings.Contains(ex.Matched.ID, "agents") {
		t.Errorf("word boundary ignored the accented letter: %+v", ex.Matched)
	}
}
