package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func TestControlLayout(t *testing.T) {
	// Before the session, so that the programs have left it when it is removed.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, ids, _ := startAnswering(t, "default")
	t.Setenv(envPane, ids["pane"])
	t.Setenv(envSession, "default")
	in, _ := json.Marshal(api.Layout{Format: api.LayoutFormatPanes, Name: "saved", Tabs: []api.LayoutTab{{
		Name: "a", Root: api.LayoutNode{Direction: api.Down, Ratio: 0.3,
			First: &api.LayoutNode{Name: "top", Dir: dir}, Second: &api.LayoutNode{Dir: dir}},
	}}})
	file := filepath.Join(dir, "layout.json")
	if err := os.WriteFile(file, in, 0o600); err != nil {
		t.Fatal(err)
	}
	ctl(t, "", 0, "layout", "apply", "--new-space", "--file", file)
	out, _ := ctl(t, "", 0, "layout", "export", "w2", "--output", "json")
	ctl(t, out, 0, "layout", "apply", "--new-space")
	again, _ := ctl(t, "", 0, "layout", "export", "w3", "--output", "json")
	if out != again {
		t.Errorf("export differs:\n%s\n%s", out, again)
	}
	ctl(t, "", 0, "layout", "export")
	ctl(t, string(in), 0, "layout", "apply")
	ctl(t, string(in), 0, "layout", "apply", "--tab", "w2:t1")
	ctl(t, string(in), 2, "layout", "apply", "w1", "--new-space")
	ctl(t, "{", 1, "layout", "apply", "--new-space")
	ctl(t, `{"format":9}`, 1, "layout", "apply", "--new-space")
}
