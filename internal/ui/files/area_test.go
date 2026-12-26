package files

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// demo is a disk with a little project.
func demo() *disk {
	d := newDisk()
	d.folders[key(d.root, "")] = []api.FileEntry{
		dir("docs"), file(".env"), file("main.go"), file("notes.txt"), file("logo.png"),
		{Name: "current", Kind: api.FileKindLink, Target: "docs", OpenDir: true},
	}
	d.folders[key(d.root, "docs")] = []api.FileEntry{file("guide.md")}
	d.folders[key(d.root, "current")] = []api.FileEntry{file("guide.md")}
	d.folders[key("/work", "")] = []api.FileEntry{dir("demo"), file("outside.txt")}
	d.folders[key("/work", "demo")] = d.folders[key(d.root, "")]
	d.folders[key("/work", "demo/docs")] = d.folders[key(d.root, "docs")]
	d.files[key(d.root, "main.go")] = text("package main\n\nfunc main() {\n\tprintln(\"hi\")\n}\n")
	d.files[key(d.root, "docs/guide.md")] = text("# Guide\n")
	d.files[key(d.root, "logo.png")] = api.FileContent{Status: api.FileBinary, Size: 4}
	d.files[key(d.root, "notes.txt")] = api.FileContent{Status: api.FileTooLarge, Size: 5 << 20}
	d.files[key("/work", "outside.txt")] = text("outside\n")
	d.marks = map[string]string{"main.go": api.MarkModified, "docs": api.MarkNew}
	return d
}

// opened starts with the area on the screen, in place of the panes.
func opened(t *testing.T, width, height int, d *disk) *fixture {
	t.Helper()
	f := start(t, width, height, d)
	f.click("Files")
	return f
}

func TestOnlyADoubleClickOpens(t *testing.T) {
	d := demo()
	d.matches = api.FileMatches{Matches: []api.FileMatch{
		{Path: "docs/guide.md", Kind: api.FileKindFile, Line: 1, Text: "# Guide"},
		{Path: "main.go", Kind: api.FileKindFile, Line: 1, Text: "package main"},
	}}
	for name, tt := range map[string]struct {
		search string // the entry of the bar that starts it
		rows   []string
		opened []string
	}{
		"list":      {"", []string{"docs/", "main.go"}, []string{"guide.md", "println"}},
		"find name": {"Find", []string{"docs/guide.md", "main.go"}, []string{"# Guide", "println"}},
		"find text": {"Find text", []string{"docs/guide.md", "main.go"}, []string{"# Guide", "println"}},
	} {
		for i, row := range tt.rows { // the first one is marked from the start
			t.Run(name+" "+row, func(t *testing.T) {
				f := opened(t, 90, 20, d)
				if tt.search != "" {
					if name == "find text" {
						f.click("More")
					}
					f.click(tt.search)
					f.type_("m")
				}
				if name == "find text" {
					f.press(enter)
				}
				f.see(tt.rows...)
				f.click(row)
				f.click(row)
				f.see(tt.rows...)
				if f.area.at.file != nil || len(f.area.at.browser.Dir()) > 0 {
					t.Fatalf("two slow clicks opened\n%s", strings.Join(f.screen(), "\n"))
				}
				f.open(row)
				f.see(tt.opened[i])
			})
		}
	}
}

func TestListFoldersHiddenAndMarks(t *testing.T) {
	f := opened(t, 90, 20, demo())
	f.see("docs/", "main.go", "current -> docs", "Find", "More")
	f.gone(".env")
	if got := f.screen(); !slices.ContainsFunc(got, func(l string) bool { return strings.Contains(l, "M   ▯ main.go") }) {
		t.Errorf("no mark of git\n%s", strings.Join(got, "\n"))
	}
	f.snapshot("list")
	f.click("hidden entries")
	f.see(".env")
	f.click("hidden entries")
	f.gone(".env")

	f.open("docs/")
	f.see("guide.md", "main.go", "▾ ▱ docs/")
	f.open("docs/")
	f.gone("guide.md")
	f.open("current ->")
	f.see("guide.md", "▾ ▱ current")
}

func TestLeavingTheSpaceIsExplicit(t *testing.T) {
	d := demo()
	f := opened(t, 90, 20, d)
	f.server.Requests()
	f.press(tea.Key{Code: tea.KeyLeft}, tea.Key{Code: tea.KeyBackspace})
	for _, r := range f.server.Requests() {
		if strings.Contains(r.Params, `"root"`) {
			t.Errorf("a request left the space: %v", r)
		}
	}
	f.more("Parent folder")
	f.see("Outside the space: /work", "outside.txt", "Back to space")
	f.snapshot("outside")
	f.open("outside.txt")
	f.see("outside")
	f.click("‹ Files")
	f.click("Back to space")
	f.see("main.go")
	f.gone("Outside the space")

	// Back at the root of the folder outside returns to the space, then leaves the area.
	f.more("Parent folder")
	f.press(esc)
	f.gone("Outside the space")
	f.see("main.go")
}

func TestOpenFiles(t *testing.T) {
	f := opened(t, 90, 16, demo())
	f.open("main.go")
	f.see("package main", "func main() {", "‹ Files")
	if !strings.Contains(f.model.View().Content, "\x1b[") {
		t.Error("no colors")
	}
	out, _ := f.area.at.file.view.View(f.area.styles, 80, 10)
	line, _, _ := strings.Cut(out, "\n")
	if !strings.Contains(line, "\x1b[3") {
		t.Errorf("no syntax color in %q", line)
	}
	f.snapshot("file")
	f.press(esc)
	f.see("Find")

	f.open("logo.png")
	f.see("Binary file.")
	f.click("‹ Files")
	f.open("notes.txt")
	f.see("Too large to show: 5120 KiB.")
}

func TestSearchInAFile(t *testing.T) {
	d := demo()
	d.files[key(d.root, "main.go")] = text(strings.Repeat("filler\n", 60) + "needle\n")
	f := opened(t, 90, 16, d)
	f.open("main.go")
	f.type_("/needle")
	f.press(enter)
	f.see("needle", "match 1/1")
	f.press(esc) // ends the search
	f.gone("match 1/1")
	f.see("‹ Files")
	f.press(esc)
	f.see("Find")
}

func TestLargeFolderStaysUsable(t *testing.T) {
	d := newDisk()
	entries := make([]api.FileEntry, 10_000)
	for i := range entries {
		entries[i] = file(fmt.Sprintf("file%05d.txt", i))
	}
	d.folders[key(d.root, "")] = entries
	d.part = 4000
	f := start(t, 90, 20, d)
	f.click("Files")
	if got := len(f.area.at.list.entries); got != len(entries) {
		t.Fatalf("%d entries", got)
	}
	f.see("file00000.txt")
	f.press(tea.Key{Code: tea.KeyEnd})
	f.see("file09999.txt")
	f.server.Requests()
	f.refresh()
	if got := f.requests(); !slices.Equal(got, []string{api.MethodFilesList}) {
		t.Errorf("a refresh of an unchanged folder asked %v", got)
	}
	f.see("file09999.txt")
}

func TestPartsStartOverWhenTheFolderChanges(t *testing.T) {
	d := newDisk()
	d.part = 2
	d.folders[key(d.root, "")] = []api.FileEntry{file("a"), file("b"), file("c"), file("d")}
	calls := 0
	f := start(t, 90, 20, d)
	f.server.Answer(api.MethodFilesList, func(raw json.RawMessage) (any, string) {
		calls++
		if calls == 2 {
			d.folders[key(d.root, "")] = []api.FileEntry{file("a"), file("new")}
		}
		return d.list(raw)
	})
	f.click("Files")
	f.see("new")
	f.gone(" c ", " d ")
	if calls != 3 {
		t.Errorf("%d requests", calls)
	}
}

func TestMouseSortsScrollsAndWraps(t *testing.T) {
	d := demo()
	d.files[key(d.root, "main.go")] = text("start " + strings.Repeat("long ", 30) + "end\n" + strings.Repeat("row\n", 50))
	d.files[key(d.root, "current")] = text("through a link\n")
	d.folders[key(d.root, "")] = append(d.folders[key(d.root, "")], api.FileEntry{Name: "also", Kind: api.FileKindLink, Target: "main.go"})
	f := opened(t, 90, 16, d)
	f.click("sort: name")
	f.see("sort: size")
	f.open("also ->") // a link to a file opens
	f.see("This file is gone.")
	f.click("‹ Files")

	f.open("▯ main.go")
	f.gone("end")
	f.click("wrap lines")
	f.see("end")
	wheel := func() {
		f.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 50, Y: 5})
		f.settle()
	}
	before := f.area.topLine(f.area.at.file.view)
	wheel()
	wheel()
	if got := f.area.topLine(f.area.at.file.view); got <= before {
		t.Errorf("the wheel stayed at line %d", got+1)
	}
}

func TestColorsAreFoundOutsideTheUpdate(t *testing.T) {
	area := New(nil)
	d := &document{root: "/r", path: "a.go"}
	area.took(d, api.FileContent{Revision: "1", Status: api.FileText, Text: "package a\n"}, nil)
	if d.view != nil || len(area.cmds) != 1 {
		t.Fatalf("colors were found at once: %d commands", len(area.cmds))
	}
	area.highlighted(area.cmds[0]().(highlightedMsg))
	if d.view == nil || d.view.Len() != 1 {
		t.Fatal("no text")
	}
	area.cmds = nil
	big := &document{root: "/r", path: "b.go"}
	area.took(big, api.FileContent{Revision: "1", Status: api.FileText, Text: strings.Repeat("x", maxColored+1)}, nil)
	if big.view == nil || len(area.cmds) != 0 {
		t.Error("a large text waits for colors")
	}
}

func TestFoldersAboveARoot(t *testing.T) {
	for root, want := range map[string][2]string{
		"/":        {"", "/"},
		"/a":       {"/", "a"},
		"/a/b":     {"/a", "b"},
		`/a/b\c`:   {"/a", `b\c`},
		`C:\`:      {"", "C:"},
		`C:\a`:     {`C:\`, "a"},
		`C:\a\b`:   {`C:\a`, "b"},
		`D:/a/b/c`: {`D:/a/b`, "c"},
	} {
		if got := [2]string{parentOf(root), baseName(root)}; got != want {
			t.Errorf("%q: parent and name %q, want %q", root, got, want)
		}
	}
}

func TestShowDirStartsInTheFolder(t *testing.T) {
	f := opened(t, 90, 20, demo())
	f.press(esc)
	sp, _ := f.client.Tab()
	f.area.ShowDir(sp.ID, []string{"docs"})
	f.click("Files")
	f.see("guide.md", "demo / docs")
}
