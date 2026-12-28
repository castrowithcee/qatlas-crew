package agent

import (
	"slices"
	"strings"
	"testing"
)

func TestInstallWays(t *testing.T) {
	c, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	for id := range installs {
		if !slices.Contains(c.Kinds(), id) {
			t.Errorf("%s is not an agent of the catalog", id)
		}
	}
	for _, id := range c.Kinds() {
		for _, goos := range []string{"linux", "darwin", "windows"} {
			guide, w := c.InstallWay(id, goos)
			if !strings.HasPrefix(guide, "https://") {
				t.Errorf("%s: guide %q", id, guide)
			}
			if w.Command == "" {
				continue
			}
			if !strings.HasPrefix(w.Source, "https://") || (w.Shell != "sh" && w.Shell != "powershell") {
				t.Errorf("%s on %s: source %q, shell %q", id, goos, w.Source, w.Shell)
			}
			if w.Package != "" && (w.Runtime != "node" || w.Command != "npm install -g "+w.Package) {
				t.Errorf("%s on %s: package %q does not fit %q", id, goos, w.Package, w.Command)
			}
		}
	}
}

func TestInstallWayBySystem(t *testing.T) {
	c, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if _, w := c.InstallWay("Claude", "windows"); w.Shell != "powershell" || w.Command == "" {
		t.Errorf("claude on windows: %+v", w)
	}
	if guide, w := c.InstallWay("opencode", "windows"); guide == "" || w != (Way{}) {
		t.Errorf("opencode on windows: %q %+v", guide, w)
	}
	if guide, w := c.InstallWay("claude", "plan9"); guide == "" || w != (Way{}) {
		t.Errorf("claude on plan9: %q %+v", guide, w)
	}
	if guide, w := c.InstallWay("vim", "linux"); guide != "" || w != (Way{}) {
		t.Errorf("unknown agent: %q %+v", guide, w)
	}
}
