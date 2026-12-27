package ui

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"

	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func sourceFolder(t *testing.T, path string) *snippetsync.Folder {
	t.Helper()
	folder, err := snippetsync.New(strings.TrimSuffix(path, ".yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return folder
}

// addSource puts a source of others with these files on the list beside the old
// file at path.
func addSource(t *testing.T, path, name string, files map[string]string) {
	t.Helper()
	for at, text := range files {
		writeSnippets(t, filepath.Join(strings.TrimSuffix(path, ".yaml"), name, filepath.FromSlash(at)), text)
	}
	remote := filepath.Join(t.TempDir(), name+".git")
	err := sourceFolder(t, path).Add(snippetsync.Entry{Name: name, Address: remote})
	if err != nil && !errors.Is(err, snippetsync.ErrExists) {
		t.Fatal(err)
	}
}

// mayWrite gives a source a remote that takes changes.
func mayWrite(t *testing.T, path, name string) {
	t.Helper()
	testutil.NoGitMaintenance(t)
	folder := sourceFolder(t, path)
	listed, err := folder.Load()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(listed, func(e snippetsync.Entry) bool { return e.Name == name })
	if out, err := exec.Command("git", "init", "--quiet", "--bare", listed[i].Address).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if err := folder.Sync(context.Background(), name); err != nil {
		t.Fatal(err)
	}
}

const ownSnippets = `snippets:
  - name: disk
    command: df -h
    tags: [ops]
  - name: restart
    command: systemctl restart {{service}}
    tags: [ops, web]
`

var qatlasFiles = map[string]string{
	snippets.SourceFile:  "name: Qatlas\n",
	"snippets/undo.yaml": "name: undo last commit\ntext: git reset --soft HEAD~1\ntags: [git]\n",
	"snippets/port.yaml": "name: who uses this port\ntext: ss -ltnp {{port}}\ntags: [ops]\nos: [linux]\n",
	"snippets/tidy.yaml": "name: tidy\ntext: |\n  git fetch --prune\n  git gc\n  git status\ntags: [git]\n",
	"scripts/largest.sh": "#!/bin/sh\ndu -xh\n",
}

var teamFiles = map[string]string{
	snippets.SourceFile:     "name: Team\n",
	"snippets/disk.yaml":    "name: disk of staging\nkind: text\ntext: Look at the disk of staging.\n",
	"snippets/release.yaml": "name: release checklist\nkind: text\ntext: Go through the list.\ntags: [release]\n",
}

// threeSources is the collection of a person who also has those of Qatlas and a
// team, on a server that names its system.
func threeSources(t *testing.T, os string, width, height int, set ...func(*Sidebar)) (*fixture, string, state.ID) {
	t.Helper()
	f, path, id := snippingOn(t, os, width, height, ownSnippets, set...)
	addSource(t, path, "qatlas", qatlasFiles)
	addSource(t, path, "team", teamFiles)
	return f, path, id
}

func (f *fixture) wantNames(want ...string) {
	f.t.Helper()
	if got := f.snippetNames(); !slices.Equal(got, want) {
		f.t.Errorf("listed %q, want %q", got, want)
	}
}

func (f *fixture) lacks(text string) {
	f.t.Helper()
	if strings.Contains(f.screen(), text) {
		f.t.Errorf("screen says %q:\n%s", text, f.screen())
	}
}

func (f *fixture) openSnippets() { f.press("ctrl+b", "&") }

func TestSnippetsOfOthersShowOnceUsedOrSearched(t *testing.T) {
	f, _, id := threeSources(t, "linux", wide, 30)
	f.openSnippets()
	f.wantNames("disk", "restart")
	f.says("Search finds 6 more from Qatlas and Team")

	f.put("disk")
	f.wantNames("disk", "n:team/disk")
	f.lacks("Search finds")
	f.on("row:n:team/disk")
	f.press("enter")
	f.wantSent(pasted(t, id, "Look at the disk of staging."))

	// Now it is used, below the heading of its source.
	f.openSnippets()
	f.wantNames("disk", "restart", "n:team/disk")
	f.says(" Team ")
	f.says("Search finds 5 more from Qatlas and Team")

	f.on("row:n:mine/restart")
	f.press("ctrl+enter")
	f.put("web")
	f.press("ctrl+enter")
	f.requests()
	f.openSnippets()
	f.wantNames("restart", "disk", "n:team/disk") // the last one used first

	f.put("nothing has this")
	f.says("Nothing matches.")
}

func TestSnippetSourceFilterIsRemembered(t *testing.T) {
	f, path, _ := snipping(t, wide, 30, ownSnippets)
	f.openSnippets()
	f.lacks("○ Mine") // there is nothing to choose
	f.press("esc")
	file := filepath.Join(t.TempDir(), "sidebar.json")
	f.model.side.file = file
	addSource(t, path, "qatlas", qatlasFiles)
	addSource(t, path, "team", teamFiles)

	f.openSnippets()
	f.says("● All  ○ Mine  ○ Qatlas  ○ Team")
	f.clickText("○ Team")
	f.wantNames("n:team/disk", "n:team/release")
	f.press("esc")
	f.openSnippets()
	f.says("● Team")
	f.wantNames("n:team/disk", "n:team/release")
	if side, err := LoadSidebar(file); err != nil || side.SnippetSource != "team" {
		t.Errorf("remembered %q, %v", side.SnippetSource, err)
	}
	f.press("backspace") // in the empty search
	f.wantNames("disk", "restart")
	f.press("shift+tab", "shift+tab", "shift+tab")
	f.says("● Mine")

	// A source that is off takes no part, and neither does the choice of it.
	f.clickText("○ Team")
	f.press("esc")
	if err := sourceFolder(t, path).SetDisabled("team", true); err != nil {
		t.Fatal(err)
	}
	f.openSnippets()
	f.says("● All  ○ Mine  ○ Qatlas")
	f.wantNames("disk", "restart")
}

func TestSnippetTagFilter(t *testing.T) {
	f, _, _ := threeSources(t, "linux", wide, 30)
	f.openSnippets()
	f.on("link:n:mine/restart:ops")
	f.wantNames("disk", "restart", "n:qatlas/port")
	f.wantSent()
	f.clickText("ops ×")
	f.wantNames("disk", "restart")
	f.on("link:n:mine/restart:web")
	f.wantNames("restart")
	f.press("backspace")
	f.wantNames("disk", "restart")
}

func TestSnippetsFollowTheSystemOfTheTerminal(t *testing.T) {
	// The client runs on something else than one of these at least.
	for os, name := range map[string]string{"windows": "Windows", "darwin": "macOS"} {
		f, _, _ := threeSources(t, os, wide, 30)
		f.openSnippets()
		f.says("Search finds 5 more")
		f.put("port")
		f.wantNames()
		f.clickText(name + " ×")
		f.wantNames("n:qatlas/port")
		f.clickText("○ " + name + " only")
		f.wantNames()
	}
	for what, c := range map[string]struct{ os, program string }{
		"fits": {"linux", "bash"}, "older server": {"", "bash"}, "unknown system": {"freebsd", "bash"},
		"ssh": {"windows", "ssh"}, "ssh of Windows": {"darwin", "ssh.exe"},
	} {
		f, _, id := threeSources(t, c.os, wide, 30)
		f.program(id, c.program)
		f.openSnippets()
		f.put("port")
		if got := f.snippetNames(); !slices.Equal(got, []string{"n:qatlas/port"}) {
			t.Errorf("%s: listed %q", what, got)
		}
		if n := len(f.goList().chips()); n != 4 {
			t.Errorf("%s: %d chips", what, n)
		}
	}
}

func TestSnippetsOfOthersInTheActions(t *testing.T) {
	f, _, id := threeSources(t, "windows", wide, 60)
	ids := f.actions("")
	if n := len(ids); n < 2 || !slices.Equal(ids[n-2:], []string{"n:mine/disk", "n:mine/restart"}) {
		t.Errorf("without a search %q", ids)
	}
	f.goList().move(f.model, len(ids))
	f.says("Search finds 5 more from Qatlas and Team")
	f.put("port")
	if ids := f.commandIDs(); slices.Contains(ids, "n:qatlas/port") {
		t.Errorf("one for Linux on Windows: %q", ids)
	}
	f.press("esc")
	// The name of the one of the team begins with it, that of the own one is it.
	ids = f.actions("disk")
	if !slices.Equal(ids, []string{"n:mine/disk", "n:team/disk"}) {
		t.Errorf("searched %q", ids)
	}
	f.press("esc")
	// Tags count too.
	if ids = f.actions("release"); !slices.Contains(ids, "n:team/release") {
		t.Errorf("searched %q", ids)
	}
	f.model.pop.(*searchList).chosen = "n:team/release"
	f.press("enter")
	f.wantSent(pasted(t, id, "Go through the list."))
	if ids = f.actions(""); ids[len(ids)-1] != "n:team/release" {
		t.Errorf("a used one does not show: %q", ids)
	}
}

func TestForeignSnippetIsNotRunUnconfirmed(t *testing.T) {
	f, _, id := threeSources(t, "linux", wide, 30)
	for _, name := range []string{"undo", "port", "tidy"} {
		f.searchSnippets(name)
		f.press("ctrl+enter")
		f.wantSent()
		f.says("Not run")
	}
	// Neither by way of the page of its values.
	f.searchSnippets("port")
	f.press("enter")
	f.put("80")
	f.press("ctrl+enter")
	f.wantSent()
	f.says("Not run")

	f.searchSnippets("port")
	f.press("enter")
	f.put("80")
	f.press("enter")
	f.wantSent(pasted(t, id, "ss -ltnp '80'"))

	// A script is found, but goes into no pane yet.
	f.searchSnippets("largest")
	f.press("enter")
	f.wantSent()
	f.says("Not possible")
}

func TestOwnSnippetThatChangedMeanwhileIsNotRun(t *testing.T) {
	f, path, _ := snipping(t, wide, 30, ownSnippets)
	f.searchSnippets("disk")
	writeSnippets(t, snippetFile(path, "disk"), "name: disk\ntext: rm -r x\n")
	f.press("ctrl+enter")
	f.wantSent()
	f.says("changed meanwhile")
}

func TestOwnVersionStandsInForItsOriginal(t *testing.T) {
	f, path, _ := threeSources(t, "linux", wide, 30)
	f.searchSnippets("undo")
	f.lacks("Delete") // nobody said that it may be written
	f.clickText("Edit")
	f.says("replaces the one from Qatlas")
	f.formTo(partText)
	f.put(" -q")
	f.press("ctrl+s")
	f.wantNames("disk", "restart", "undo-last-commit")
	f.put("undo")
	f.wantNames("undo-last-commit")
	if e, _ := f.model.readSnippets(f.client.Focused()).find("n:mine/undo-last-commit"); e.Replaces != "qatlas/undo" {
		t.Errorf("replaces %q", e.Replaces)
	}

	f.clickText("Delete")
	f.says("The original from Qatlas comes back.")
	f.press("enter")
	f.wantNames("disk", "restart")
	f.put("undo")
	f.wantNames("n:qatlas/undo")
	if len(loaded(t, path)) != 2 {
		t.Error("the own version is still there")
	}
}

func TestSnippetOfASourceThatTakesChanges(t *testing.T) {
	f, path, _ := threeSources(t, "linux", wide, 30)
	mayWrite(t, path, "team")
	f.searchSnippets("checklist")
	f.clickText("Edit")
	f.formTo(partText)
	f.put(" Twice.")
	f.press("ctrl+s")
	// It was never used, so its source shows, and the choice of the person stays.
	f.wantNames("n:team/disk", "n:team/release")
	if f.goList().chosen != "n:team/release" || f.model.side.SnippetSource != "" {
		t.Errorf("chosen %q, remembered %q", f.goList().chosen, f.model.side.SnippetSource)
	}
	if got := team(t, path); got[1].Command != "Go through the list. Twice." {
		t.Errorf("saved %+v", got)
	}
	f.clickText("Delete")
	f.says("It is gone for everyone who uses Team.")
	f.press("enter")
	if got := team(t, path); len(got) != 1 {
		t.Errorf("after delete %+v", got)
	}
}

func TestSnippetsOfOthersShowClean(t *testing.T) {
	f, path, _ := snipping(t, wide, 30, ownSnippets)
	addSource(t, path, "bad", map[string]string{
		snippets.SourceFile:     "name: \"B\\u202ead\"\n",
		"snippets/a.yaml":       "name: \"a\\u202eb\"\ntext: \"x\\u202ey\\n\\tz\"\ntags: [\"t\\u202eg\"]\n",
		"snippets/b\u202e.yaml": "name: [\n", "snippets/c.yaml": "name: [\n",
	})
	check := func() {
		t.Helper()
		if strings.ContainsRune(f.screen(), '\u202e') {
			t.Errorf("a direction mark reached the screen:\n%s", f.screen())
		}
	}
	f.openSnippets()
	f.says("Bad: 2 files cannot be read")
	f.clickText("○ Bad")
	f.says("tg")
	check()
	f.on("link:n:bad/a:t\u202eg")
	f.says("tg ×")
	check()
	f.press("esc")
	f.actions("z")
	f.says("xy +1")
	check()
}

func TestSnippetsWithADamagedListOfSources(t *testing.T) {
	f, path, _ := snipping(t, wide, 30, ownSnippets)
	list := filepath.Join(strings.TrimSuffix(path, ".yaml"), "sources.yaml")
	writeSnippets(t, list, "sources: [\n")
	f.openSnippets()
	if !strings.Contains(f.reasons(), "sources.yaml") || len(f.goList().buttons) != 0 {
		t.Errorf("reason %q, %d buttons", f.reasons(), len(f.goList().buttons))
	}
	if content(t, list) != "sources: [\n" {
		t.Error("the list was written")
	}
}

func TestSnippetSourcesScreens(t *testing.T) {
	useTidy := func(f *fixture) {
		f.searchSnippets("tidy")
		f.press("enter")
		f.requests()
		f.model.hint = copyHint{}
	}
	f, _, _ := threeSources(t, "windows", wide, 24)
	useTidy(f)
	f.openSnippets()
	f.snapshot("snippets_sources")
	f.on("link:n:qatlas/tidy:git")
	f.snapshot("snippets_tag")
	f.press("backspace")
	f.put("t")
	f.snapshot("snippets_search")
	f.press("esc")
	f.actions("di")
	f.snapshot("snippets_actions")

	n, _, _ := threeSources(t, "windows", 40, 24, func(s *Sidebar) { s.Narrow = nil })
	useTidy(n)
	n.openSnippets()
	n.snapshot("snippets_sources_narrow")
	n.press("esc")
	n.send(ctrlSpace, tea.PasteMsg{Content: "di"})
	n.snapshot("snippets_actions_narrow")
}
