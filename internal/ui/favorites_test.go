package ui

import (
	"os"
	"path/filepath"
	"testing"
)

func favoritesFile(t *testing.T, content string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "favorites.yaml")
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestFavoritesInTheSidebar(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.withHomes()
		file := favoritesFile(t, "favorites:\n  - {path: /srv/own, name: \"Own\\e[31m\"}\n  - {host: one, path: ~/docs}\n"+
			"  - {host: \"ann@other:2200\", path: /opt/far}\n")
		f.model.side.Favorites.File = file
		f.model.side.Setup = &Setup{}
		f.clickOn("files")
		f.sees("Favorites", true)
		f.sees("docs", true)
		f.sees("ann@other", true)

		f.clickOn("place:favorite:1")
		f.shown("one", "/home/me/docs")

		// Another program writes the file.
		if err := os.WriteFile(file, []byte("favorites:\n  - {host: \"ann@other:2200\", path: /opt/new}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		f.send(favoritesDue{})
		f.settle()
		f.sees("new", true)

		f.clickOn("place:favorite:0")
		form, ok := f.model.pop.(*machineForm)
		if !ok {
			t.Fatalf("no form\n%s", f.screen())
		}
		for i, want := range map[int]string{addAddress: "other", addUser: "ann", addPort: "2200"} {
			if got := form.fields[i].String(); got != want {
				t.Errorf("field %d is %q, want %q", i, got, want)
			}
		}
	})
}

func TestDamagedFavoritesSayIt(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.withHomes()
		const broken = "favorites: [\n"
		f.model.side.Favorites.File = favoritesFile(t, broken)
		f.clickOn("files")
		f.sees("Cannot read the file", true)
		if b, _ := os.ReadFile(f.model.side.Favorites.File); string(b) != broken {
			t.Error("changed")
		}
	})
}

func TestFavoritesBesideAnOpenFile(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := withRealFiles(t)
		f.model.side.Favorites.File = favoritesFile(t, "favorites:\n  - {host: one, path: /srv/own}\n")
		f.opens("a.txt")
		f.send(favoritesDue{})
		f.settle()
		f.sees("own", true)

		f.clickOn("place:favorite:0")
		f.shown("one", "/srv/own")
		f.wantKinds("own", "a.txt")
	})
}
