package files

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func TestFavoritesInTheMenu(t *testing.T) {
	d := newDisk()
	d.folders[key(d.root, "")] = []api.FileEntry{dir("docs"), file("top.txt")}
	f := start(t, 100, 30, d)
	f.listed()
	f.server.SetDirs(api.Dirs{Path: "/work"})
	list := filepath.Join(t.TempDir(), "favorites.yaml")
	f.side.Favorites.File, f.side.Favorites.After = list, f.after
	f.wake()
	f.settle()
	says := func(want ...string) {
		t.Helper()
		b, _ := os.ReadFile(list)
		for _, w := range want {
			if !strings.Contains(string(b), w) {
				t.Errorf("no %q in\n%s", w, b)
			}
		}
	}

	f.rightClick("docs/")
	f.choose("Add to favorites")
	says("path: ~/demo/docs", "kind: folder")
	f.rightClick("top.txt")
	f.choose("Add to favorites")
	says("path: ~/demo/top.txt", "kind: file")
	f.rightClick("docs/")
	f.choose("Remove from favorites")
	if b, _ := os.ReadFile(list); strings.Contains(string(b), "docs") {
		t.Errorf("still there\n%s", b)
	}
}
