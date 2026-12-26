package files

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// deep is a space with a folder in a folder, and the matches of a search for "api".
func deep() *disk {
	d := demo()
	d.folders[key(d.root, "docs")] = append(d.folders[key(d.root, "docs")], dir("api"))
	d.folders[key(d.root, "docs/api")] = nil
	d.matches = api.FileMatches{Matches: []api.FileMatch{
		{Path: "docs/api", Kind: api.FileKindDir},
		{Path: "docs/api.md", Kind: api.FileKindFile},
		{Path: "docs/apis", Kind: api.FileKindLink},
	}}
	return d
}

func TestSearchingTheFolderToMoveTo(t *testing.T) {
	for name, search := range map[string]func(f *fixture){
		"typed":  func(f *fixture) { f.type_("*api") },
		"pasted": func(f *fixture) { f.type_("*"); f.send(tea.PasteMsg{Content: "api"}); f.settle() },
	} {
		for how, open := range map[string]func(f *fixture){
			"mouse":  func(f *fixture) { f.open("docs/api") },
			"key":    func(f *fixture) { f.press(enter) },
			"button": func(f *fixture) { f.press(tea.Key{Code: tea.KeyDown}); f.click("Open") },
		} {
			t.Run(name+" "+how, func(t *testing.T) {
				d := deep()
				f := opened(t, 100, 30, d)
				f.rightClick(mainGo)
				f.choose("Move")
				f.press(tea.Key{Code: '/', Text: "/"})
				search(f)
				f.see("docs/api")
				f.gone("api.md", "apis", "Searching…", "Move here")
				open(f)
				f.see("Move here")
				f.gone("docs/api")
				f.click("Move here")
				if len(d.moves) != 1 || d.moves[0].Into != "docs/api" || !slices.Equal(d.moves[0].Paths, []string{mainGo}) {
					t.Errorf("moves %+v", d.moves)
				}
			})
		}
	}
}

func TestFoldersToMoveAreNoMatches(t *testing.T) {
	d := deep()
	d.matches.Matches = append(d.matches.Matches, api.FileMatch{Path: "docs", Kind: api.FileKindDir},
		api.FileMatch{Path: "docs-api", Kind: api.FileKindDir})
	f := opened(t, 100, 30, d)
	f.rightClick("docs/")
	f.choose("Move")
	f.press(tea.Key{Code: '/', Text: "/"})
	f.type_("*api")
	f.see("docs-api")
	f.gone("docs/", "Searching…")
	d.matches = api.FileMatches{Matches: []api.FileMatch{{Path: "api.md", Kind: api.FileKindFile}}}
	f.type_("x")
	f.see("No match")
}

func TestLeavingTheSearchForAFolder(t *testing.T) {
	f := opened(t, 100, 30, deep())
	start := func() {
		f.rightClick(mainGo)
		f.choose("Move")
		f.press(tea.Key{Code: '/', Text: "/"})
		f.type_("*ap")
		f.requests()
		f.send(tea.KeyPressMsg{Code: 'i', Text: "i"}) // the answer is not taken in yet
		f.see("Searching…")
	}
	start()
	f.press(esc, esc) // the matches, then the field
	f.see("Move main.go to", "Move here", "docs/")
	if got := f.requests(); !slices.Equal(got, []string{api.MethodFilesFind, api.MethodFilesFind}) {
		t.Errorf("asked %v", got)
	}
	f.press(esc)
	f.see(mainGo)
	f.gone("Move here")

	start()
	f.press(tea.Key{Code: tea.KeyDown}, keyH) // leaves the field, and no folder is meant yet
	f.see("docs/api")
	f.click("Back")
	f.see("Move here", "docs/")
	f.gone("*api")

	f.press(tea.Key{Code: '/', Text: "/"})
	f.type_("*ap")
	f.press(tea.Key{Code: tea.KeyDown})
	f.requests()
	f.click("Back")
	f.click("Cancel")
	if got := f.requests(); len(got) != 0 {
		t.Errorf("an answered search was canceled: %v", got)
	}
}
