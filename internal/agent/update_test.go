package agent

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func ruleFile(id, version, state string) string {
	return fmt.Sprintf("id = %q\nversion = %q\n[[rules]]\nid = \"new\"\nstate = %q\ncontains = [\"stop\"]\n", id, version, state)
}

type indexed struct{ agent, version, file string }

// ruleServer serves the files with an index of the entries.
func ruleServer(t *testing.T, files map[string]string, entries ...indexed) *httptest.Server {
	t.Helper()
	var rows []string
	for _, e := range entries {
		rows = append(rows, fmt.Sprintf(`{"agent":%q,"version":%q,"sha256":%q}`, e.agent, e.version, checksum([]byte(e.file))))
	}
	body := map[string]string{"/" + IndexFile: fmt.Sprintf(`{"format":1,"rules":[%s]}`, strings.Join(rows, ","))}
	for name, content := range files {
		body["/"+name] = content
	}
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		content, ok := body[r.URL.Path]
		if !ok || r.UserAgent() != userAgent {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, content)
	}))
	t.Cleanup(s.Close)
	return s
}

func loadCached(t *testing.T, override, cache string) *Catalog {
	t.Helper()
	c, err := Load(override)
	if err != nil {
		t.Fatal(err)
	}
	c.UseCache(cache)
	return c
}

func judged(c *Catalog, id string) Explain { return c.Evaluate(id, Input{Screen: "stop"}) }

const newer = "2999.01.01"

func TestUpdateTakesNewerRulesAndKeepsThem(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "rules")
	file := ruleFile("claude", newer, "blocked")
	s := ruleServer(t, map[string]string{"claude.toml": file}, indexed{"claude", newer, file})
	c := loadCached(t, "", cache)
	if err := c.Update(context.Background(), s.Client(), s.URL); err != nil {
		t.Fatal(err)
	}
	for name, cat := range map[string]*Catalog{"fetched": c, "after a restart without network": loadCached(t, "", cache)} {
		ex := judged(cat, "claude")
		if ex.State != Blocked || ex.Version != newer || ex.Source.Kind != "downloaded" || ex.Source.Path == "" {
			t.Errorf("%s: %+v", name, ex)
		}
		if _, ok := cat.Lookup("claude-code"); !ok {
			t.Errorf("%s: alias lost", name)
		}
	}
}

func TestUpdateRefusesBadFiles(t *testing.T) {
	bundled, _ := Load("")
	current := judged(bundled, "claude").Version
	big := ruleFile("claude", newer, "blocked") + "#" + strings.Repeat("x", maxFileBytes)
	cases := map[string]indexed{
		"broken":          {"claude", newer, "id = "},
		"older":           {"claude", newer, ruleFile("claude", "1", "blocked")},
		"same version":    {"claude", newer, ruleFile("claude", current, "blocked")},
		"too large":       {"claude", newer, big},
		"other agent":     {"claude", newer, ruleFile("codex", newer, "blocked")},
		"not the version": {"claude", newer + ".1", ruleFile("claude", newer, "blocked")},
		"no version":      {"claude", newer, "id = \"claude\"\n[[rules]]\nid = \"new\"\ncontains = [\"stop\"]\n"},
		"newer engine":    {"claude", newer, "min_engine_version = 99\n" + ruleFile("claude", newer, "blocked")},
	}
	for name, e := range cases {
		cache := t.TempDir()
		good := ruleFile("codex", newer, "blocked")
		s := ruleServer(t, map[string]string{"claude.toml": e.file, "codex.toml": good}, e, indexed{"codex", newer, good})
		c := loadCached(t, "", cache)
		if err := c.Update(context.Background(), s.Client(), s.URL); err == nil {
			t.Errorf("%s: no error", name)
		}
		if ex := judged(c, "claude"); ex.Source.Kind != "bundled" || ex.Version != current {
			t.Errorf("%s: claude changed: %+v", name, ex)
		}
		if _, err := os.Stat(c.cacheFile("claude")); err == nil {
			t.Errorf("%s: stored", name)
		}
		if judged(c, "codex").Version != newer {
			t.Errorf("%s: stopped the other file", name)
		}
	}
}

func TestUpdateRefusesBadSources(t *testing.T) {
	file := ruleFile("claude", newer, "blocked")
	good := ruleServer(t, map[string]string{"claude.toml": file}, indexed{"claude", newer, file})
	plain := httptest.NewServer(good.Config.Handler)
	defer plain.Close()
	redirect := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL+r.URL.Path, http.StatusFound)
	}))
	defer redirect.Close()
	serve := func(body string) *httptest.Server {
		s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, body) }))
		t.Cleanup(s.Close)
		return s
	}
	for name, s := range map[string]*httptest.Server{
		"plain http":      plain,
		"redirect":        redirect,
		"format":          serve(`{"format":2,"rules":[]}`),
		"index too large": serve(`{"format":1}` + strings.Repeat(" ", maxFileBytes)),
	} {
		c := loadCached(t, "", t.TempDir())
		if err := c.Update(context.Background(), good.Client(), s.URL); err == nil {
			t.Errorf("%s: no error", name)
		}
		if judged(c, "claude").Source.Kind != "bundled" {
			t.Errorf("%s: rules changed", name)
		}
	}
	// Names of the index never become paths.
	s := ruleServer(t, nil, indexed{"../claude", newer, file}, indexed{"claude-code", newer, file})
	c := loadCached(t, "", t.TempDir())
	if err := c.Update(context.Background(), s.Client(), s.URL); err != nil {
		t.Error(err)
	}
}

func TestStoredRulesYieldToNewerBundledAndOwnOnes(t *testing.T) {
	cache, own := t.TempDir(), t.TempDir()
	c := loadCached(t, "", cache)
	if err := c.keep("claude", ruleFile("claude", "1", "blocked")); err != nil {
		t.Fatal(err)
	}
	if ex := judged(loadCached(t, "", cache), "claude"); ex.Source.Kind != "bundled" {
		t.Errorf("older stored rules won: %+v", ex)
	}
	if err := c.keep("claude", ruleFile("claude", newer, "blocked")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(own, "claude.toml")
	if err := os.WriteFile(path, []byte(ruleFile("claude", "1", "working")), 0o600); err != nil {
		t.Fatal(err)
	}
	if ex := judged(loadCached(t, own, cache), "claude"); ex.State != Working || ex.Source.Path != path {
		t.Errorf("own rules lost: %+v", ex)
	}
	if err := os.WriteFile(path, []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ex := judged(loadCached(t, own, cache), "claude"); ex.Version != newer || ex.Warning == "" {
		t.Errorf("broken own file: %+v", ex)
	}
	var out strings.Builder
	if code := RunCLI([]string{"explain", "claude"}, strings.NewReader("stop"), &out, &out, "", cache); code != 0 ||
		!strings.Contains(out.String(), "rules:  downloaded "+c.cacheFile("claude")) {
		t.Errorf("explain: %d %s", code, out.String())
	}
}

// A running pane takes new rules without new output and keeps its status until
// then, while other panes are looked at.
func TestTrackerTakesNewRules(t *testing.T) {
	file := ruleFile("claude", newer, "blocked")
	s := ruleServer(t, map[string]string{"claude.toml": file}, indexed{"claude", newer, file})
	c := loadCached(t, "", t.TempDir())
	tr, now := NewTracker(c), time.Now()
	tr.Program(now, 1, Front{Agent: "claude"})
	now = now.Add(startupGrace)
	look := func() {
		if tr.NeedsScreen(now, 1) {
			tr.Screen(now, 1, c.Evaluate("claude", Input{Screen: "stop"}))
		}
	}
	look()
	if tr.Status().State != Idle || tr.NeedsScreen(now, 1) {
		t.Fatalf("before: %+v", tr.Status())
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 200 {
			judged(c, "claude")
			c.Lookup("claude")
		}
	})
	if err := c.Update(context.Background(), s.Client(), s.URL); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if tr.Status().State != Idle {
		t.Fatalf("status lost: %+v", tr.Status())
	}
	look()
	if tr.Status().State != Blocked {
		t.Errorf("after: %+v", tr.Status())
	}
}

func TestIndexMatchesFiles(t *testing.T) {
	want, err := BuildIndex(os.DirFS("manifests"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join("manifests", IndexFile))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Error("index.json is out of date, run: just rule-index")
	}
}

func TestCompareVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{{"2", "10", -1}, {"1.0", "1", 0}, {"2026.12.05.2", "2026.12.05", 1}} {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Errorf("compare(%s, %s) = %d", c.a, c.b, got)
		}
	}
}
