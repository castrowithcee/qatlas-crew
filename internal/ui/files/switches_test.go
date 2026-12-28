package files

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
)

// switched is the list of d, whose client reads and writes the settings file at path as the program does.
func switched(t *testing.T, path string, d *disk) *fixture {
	t.Helper()
	settings, _, err := config.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	f := start(t, 90, 20, d)
	f.side.ConfigFile = path
	f.side.Alerts.Reload = func() { settings.Reload() }
	f.area.Switches = func() config.FileSwitches { return settings.Config().Files }
	f.click("Files")
	return f
}

func gitDisk() *disk {
	d := demo()
	d.folders[key(d.root, "")] = append(d.folders[key(d.root, "")], dir(".git"), dir("bare"), dir("tree"))
	d.folders[key(d.root, "bare")] = []api.FileEntry{dir(".git")}
	d.folders[key(d.root, "tree")] = []api.FileEntry{file(".git"), file("a.go")}
	return d
}

func TestSwitchesAreKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("format: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := switched(t, path, gitDisk())
	f.gone(".env", " .git/")

	f.click("hidden entries")
	f.see(".env")
	f.gone(" .git/")
	f.open("tree/")
	f.see("a.go")
	f.gone("▯ .git")

	f.click("] .git")
	f.see(" .git/", "▯ .git")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"files_show_hidden: true", "files_show_git: true"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("no %q in the settings\n%s", want, data)
		}
	}

	// Another client, as after a restart, starts with the same, in a list of its own.
	again := switched(t, path, gitDisk())
	again.see(".env", " .git/")

	// A change of the file, as by the settings page, holds in the open list.
	if err := os.WriteFile(path, []byte("format: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	again.side.Alerts.Reload()
	again.send(tea.WindowSizeMsg{Width: 90, Height: 20}) // draws again, as the frame does after it saved
	again.gone(".env", " .git/")
}

func TestFolderWithOnlyGitSaysSo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("format: 1\nfiles_show_hidden: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := switched(t, path, gitDisk())
	f.open("bare/")
	f.see("Only .git here. Turn on .git below.")
	f.click("] .git")
	f.gone("Only .git here")
}
