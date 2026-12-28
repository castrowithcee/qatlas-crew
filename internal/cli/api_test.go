package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func TestAPISchema(t *testing.T) {
	newHome(t) // needs no session
	want, err := api.NewDocument().Encode()
	if err != nil {
		t.Fatal(err)
	}
	if out, _ := ctl(t, "", 0, "api", "schema"); !strings.Contains(out, "schema_version: ") ||
		!strings.Contains(out, "qcrew api schema --file PATH") || len(out) > 500 {
		t.Errorf("summary:\n%s", out)
	}
	if out, _ := ctl(t, "", 0, "api", "schema", "--json"); out != string(want) {
		t.Errorf("--json differs from the document")
	}
	dir := t.TempDir()
	t.Chdir(dir)
	ctl(t, "", 0, "api", "schema", "--file", "s.json")
	if got, err := os.ReadFile(filepath.Join(dir, "s.json")); err != nil || string(got) != string(want) {
		t.Errorf("--file: %v", err)
	}
	// A target that cannot be replaced leaves nothing behind.
	if err := os.MkdirAll(filepath.Join(dir, "taken", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	ctl(t, "", 1, "api", "schema", "--file", "taken")
	ctl(t, "", 1, "api", "schema", "--file", filepath.Join("missing", "s.json"))
	ctl(t, "", 2, "api", "schema", "--json", "--file", "s.json")
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Errorf("left behind: %v %v", entries, err)
	}
}

func TestAPISnapshot(t *testing.T) {
	newHome(t)
	t.Setenv(envSession, "")
	if _, msg := ctl(t, "", 1, "api", "snapshot"); !strings.Contains(msg, "is not running") {
		t.Errorf("without a session: %s", msg)
	}
	startAnswering(t, "work")
	out, _ := ctl(t, "", 0, "api", "snapshot", "--session", "work")
	var st api.State
	if err := json.Unmarshal([]byte(out), &st); err != nil || len(st.Spaces) != 1 || st.View != nil {
		t.Errorf("snapshot: %v\n%s", err, out)
	}
}

func TestProgramHandsOverEveryMethodCommand(t *testing.T) {
	for _, m := range api.Methods {
		if m.Command == nil {
			continue
		}
		if name, _, _ := strings.Cut(m.Command.Path, " "); !slices.Contains(ControlCommands, name) {
			t.Errorf("%s: qcrew does not know %q", m.Name, name)
		}
	}
}
