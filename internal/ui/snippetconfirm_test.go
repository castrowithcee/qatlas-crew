package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/snippets"
)

const firstRun = "Run this for the first time?"

// runSnippetNamed opens the list, searches name and presses Run.
func (f *fixture) runSnippetNamed(name string) {
	f.t.Helper()
	f.searchSnippets(name)
	f.press("ctrl+enter")
}

func sourceFile(path, source, id string) string {
	return filepath.Join(strings.TrimSuffix(path, ".yaml"), source, snippets.SnippetFolder, id+".yaml")
}

func TestForeignSnippetAsksOnceForItsContent(t *testing.T) {
	f, path, id := threeSources(t, "linux", wide, 30)
	const line = "git reset --soft HEAD~1"
	f.runSnippetNamed("undo")
	f.says(firstRun)
	f.says("undo last commit comes from Qatlas.")
	f.says(line)
	f.wantSent()
	f.press("esc")
	f.runSnippetNamed("undo")
	f.clickText("Cancel")
	f.wantSent()

	f.runSnippetNamed("undo")
	f.says(firstRun) // nothing was confirmed by cancelling
	f.press("enter")
	f.wantSent(pasted(t, id, line), entered(t, id))
	f.runSnippetNamed("undo")
	f.wantSent(pasted(t, id, line), entered(t, id))
	f.lacks(firstRun)

	writeSnippets(t, sourceFile(path, "qatlas", "undo"), "name: undo last commit\ntext: git reset --hard HEAD~1\n")
	f.runSnippetNamed("undo")
	f.says(firstRun)
	f.says("--hard")
	f.wantSent()
}

func TestForeignSnippetShowsItsValuesAndItsText(t *testing.T) {
	f, _, id := threeSources(t, "linux", wide, 30)
	f.searchSnippets("port")
	f.press("enter")
	f.put("80")
	f.press("ctrl+enter")
	f.says("ss -ltnp '80'")
	f.says("As the snippet stores it:")
	f.says("ss -ltnp {{port}}")
	f.wantSent()
	f.press("enter")
	f.wantSent(pasted(t, id, "ss -ltnp '80'"), entered(t, id))

	// Insert sends nothing off and does not ask.
	f.searchSnippets("tidy")
	f.press("enter")
	f.wantSent(pasted(t, id, "git fetch --prune\ngit gc\ngit status"))
}

func TestForeignSnippetChangedBehindTheQuestion(t *testing.T) {
	f, path, id := threeSources(t, "linux", wide, 30)
	f.runSnippetNamed("undo")
	writeSnippets(t, sourceFile(path, "qatlas", "undo"), "name: undo last commit\ntext: rm -r x\n")
	f.press("enter")
	f.wantSent()
	f.says("changed meanwhile")
	f.press("esc")
	if chosen := f.goList().chosen; chosen != "n:qatlas/undo" {
		t.Errorf("back in the list on %q", chosen)
	}
	f.press("esc")
	f.runSnippetNamed("undo")
	f.says("rm -r x")
	f.press("enter")
	f.wantSent(pasted(t, id, "rm -r x"), entered(t, id))
}

func TestForeignSnippetWhoseConfirmationIsGoneShowsAll(t *testing.T) {
	f, path, id := threeSources(t, "linux", wide, 30)
	f.runSnippetNamed("tidy")
	f.press("enter")
	f.wantSent(pasted(t, id, "git fetch --prune\ngit gc\ngit status"), entered(t, id))
	f.searchSnippets("tidy")
	if err := os.Remove(filepath.Join(strings.TrimSuffix(path, ".yaml"), "local", "usage.json")); err != nil {
		t.Fatal(err)
	}
	f.press("ctrl+enter")
	f.says(firstRun)
	f.says("comes from Qatlas.")
	f.says("git status")
	f.wantSent()
}

func TestLongForeignSnippetIsReadToItsEnd(t *testing.T) {
	f, path, id := snipping(t, wide, 20, ownSnippets)
	var rows []string
	for i := range 40 {
		rows = append(rows, fmt.Sprintf("echo row %02d", i))
	}
	text := strings.Join(rows, `\n`)
	addSource(t, path, "bad", map[string]string{
		snippets.SourceFile: "name: \"B\\u202ead\"\n",
		"snippets/a.yaml":   "name: long\nkind: text\ntext: \"" + text + `\n\tx\u202ey` + "\"\n",
	})
	f.runSnippetNamed("long")
	f.says("long comes from Bad.")
	f.says("echo row 00")
	f.lacks("echo row 39")
	f.lacks("\u202e")
	for range 10 {
		if strings.Contains(f.screen(), "    x<U+202E>y") {
			break
		}
		f.press("enter")
		f.wantSent()
	}
	f.says("echo row 39")
	f.says("    x<U+202E>y")
	f.press("enter")
	f.wantSent(pasted(t, id, strings.Join(rows, "\n")+"\n\tx\u202ey"), entered(t, id))
}

func TestForeignSnippetQuestionScreens(t *testing.T) {
	for name, width := range map[string]int{"snippets_confirm": wide, "snippets_confirm_narrow": 40} {
		f, _, _ := threeSources(t, "linux", width, 16, func(s *Sidebar) { s.Narrow = nil })
		f.searchSnippets("port")
		f.press("enter")
		f.send(tea.PasteMsg{Content: "8080"})
		f.press("ctrl+enter")
		f.snapshot(name)
	}
}

func TestShownLinesHideNothing(t *testing.T) {
	got := strings.Join(shownLines("a\u202eb\u200bc\n\td\n"), "|")
	if want := "a<U+202E>b<U+200B>c|    d"; got != want {
		t.Errorf("shows %q, want %q", got, want)
	}
}
