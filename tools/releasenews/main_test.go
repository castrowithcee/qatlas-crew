package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	const titled = "## v2.0.0\n\n### Title\nA sentence.\n"
	if err := run(titled, "v2.0.0", ""); err != nil {
		t.Error(err)
	}
	const text = "## v1.1.0\n\n### New\n- this\n\n## v1.0.0\n- that\n\n## v0.9.0\n### Empty\n"
	for _, version := range []string{"v1.2.0", "v0.9.0", "v1.1.0-rc.1"} {
		if err := run(text, version, ""); err == nil || !strings.Contains(err.Error(), "no news for "+version) {
			t.Errorf("%s: %v", version, err)
		}
	}
	out := t.TempDir()
	if err := run(text, "v1.1.0", out); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"news.md": text, "notes.md": "### New\n- this\n"} {
		if got, err := os.ReadFile(filepath.Join(out, name)); err != nil || string(got) != want {
			t.Errorf("%s is %q, %v", name, got, err)
		}
	}
}
