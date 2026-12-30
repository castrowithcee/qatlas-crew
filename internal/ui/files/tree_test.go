package files

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

var (
	left  = tea.Key{Code: tea.KeyLeft}
	right = tea.Key{Code: tea.KeyRight}
	up    = tea.Key{Code: tea.KeyUp}
	home  = tea.Key{Code: tea.KeyHome}
)

// nested is a disk with a file of the same name in every folder.
func nested() *disk {
	d := newDisk()
	d.folders[key(d.root, "")] = []api.FileEntry{
		dir("docs"), dir("empty"), dir("src"), {Name: "link", Kind: api.FileKindLink, Target: "src", OpenDir: true},
		file("same.txt"), file("top.txt"),
	}
	d.folders[key(d.root, "docs")] = []api.FileEntry{dir("api"), file("same.txt"), file("guide.md")}
	d.folders[key(d.root, "docs/api")] = []api.FileEntry{file("same.txt"), file("deep.txt")}
	d.folders[key(d.root, "empty")] = nil
	d.folders[key(d.root, "src")] = []api.FileEntry{file("same.txt"), file("code.go")}
	d.folders[key(d.root, "link")] = d.folders[key(d.root, "src")]
	d.folders[key("/work", "")] = []api.FileEntry{dir("demo"), dir("other")}
	d.folders[key("/", "")] = []api.FileEntry{dir("etc"), dir("work")}
	for at, entries := range maps.Clone(d.folders) {
		root, path, _ := strings.Cut(at, "|")
		if root == d.root {
			d.folders[key("/work", strings.TrimSuffix("demo/"+path, "/"))] = entries
			d.folders[key("/", strings.TrimSuffix("work/demo/"+path, "/"))] = entries
		}
		for _, e := range entries {
			if e.Kind == api.FileKindFile {
				where := strings.TrimPrefix(path+"/"+e.Name, "/")
				d.files[key(root, where)] = text("text of " + where + "\n")
				d.files[key("/", strings.TrimPrefix(root+"/"+where, "/"))] = text("text of " + where + "\n")
			}
		}
	}
	d.folders[key("/", "work")] = d.folders[key("/work", "")]
	return d
}

// goAt marks the entry of a path, opening the folders above it.
func (f *fixture) goAt(path string) {
	f.t.Helper()
	f.area.expose(f.area.at, path)
	f.send(ui.Wake())
	f.settle()
	f.isAt(path)
}

func (f *fixture) isAt(path string) {
	f.t.Helper()
	if got := f.area.at.markedPath(); got != path {
		f.t.Fatalf("marked %q, want %q\n%s", got, path, strings.Join(f.screen(), "\n"))
	}
}

// sized is what stands behind a name: its mark of git and its size.
var sized = regexp.MustCompile(`( +[•?MS!])?( +\d+ B)? *$`)

// rows are the names in the list with the arrows of the folders, "..", and what else stands in a row.
func (f *fixture) rows() (out []string) {
	f.t.Helper()
	x, y := f.at("NAME")
	for _, line := range f.screen()[y+2:] {
		cells := []rune(line)
		if len(cells) < x || strings.Contains(line, "Hidden") || strings.Contains(line, "Sort:") {
			break
		}
		name := sized.ReplaceAllString(string(cells[x-2:]), "")
		if name = strings.TrimSpace(strings.NewReplacer("▱ ", "", "▯ ", "", "▤ ", "").Replace(name)); name != "" {
			out = append(out, name)
		}
	}
	return out
}

func (f *fixture) lists(want ...string) {
	f.t.Helper()
	if got := f.rows(); !slices.Equal(got, want) {
		f.t.Fatalf("rows %q, want %q\n%s", got, want, strings.Join(f.screen(), "\n"))
	}
}

// pickAt selects the entries of paths.
func (f *fixture) pickAt(paths ...string) {
	f.t.Helper()
	for _, path := range paths {
		f.goAt(path)
		f.press(space)
	}
}

var closed = []string{"..", "▸ docs/", "▸ empty/", "▸ link -> src", "▸ src/", "same.txt", "top.txt"}

func TestFoldersOpenAndCloseByMouseAndKey(t *testing.T) {
	open := []string{"..", "▾ docs/", "▸ api/", "guide.md", "same.txt", "▸ empty/", "▸ link -> src", "▸ src/", "same.txt", "top.txt"}
	for name, how := range map[string][2]func(f *fixture){
		"arrow":        {func(f *fixture) { f.click("▸ ▱ docs") }, func(f *fixture) { f.click("▾ ▱ docs") }},
		"double click": {func(f *fixture) { f.open("docs/") }, func(f *fixture) { f.open("docs/") }},
		"arrow keys":   {func(f *fixture) { f.press(home, down, right) }, func(f *fixture) { f.press(left) }},
		"enter":        {func(f *fixture) { f.press(home, down, enter) }, func(f *fixture) { f.press(enter) }},
		"left inside":  {func(f *fixture) { f.press(home, down, right) }, func(f *fixture) { f.press(down, down, left, left) }},
	} {
		t.Run(name, func(t *testing.T) {
			f := opened(t, 100, 40, nested())
			f.lists(closed...)
			for range 2 {
				how[0](f)
				f.lists(open...)
				f.refresh()
				f.lists(open...)
				how[1](f)
				f.lists(closed...)
				f.refresh()
				f.lists(closed...)
				f.isAt("docs")
			}
		})
	}
}

func TestAClosedFolderKeepsWhatIsOpenInIt(t *testing.T) {
	f := opened(t, 100, 40, nested())
	f.goAt("docs/api/deep.txt")
	for _, between := range []func(){func() {}, func() { f.refresh() }} {
		f.goAt("docs")
		f.press(left)
		between()
		f.lists(closed...)
		f.press(right)
		f.see("deep.txt")
		f.isAt("docs")
	}
	f.goAt("docs/api")
	f.press(left)
	f.refresh()
	f.goAt("docs")
	f.press(left, right)
	f.refresh()
	f.gone("deep.txt") // the user closed this one
}

func TestUpLeadsOneFolderHigherToTheRoot(t *testing.T) {
	ways := map[string]func(f *fixture){
		"double click": func(f *fixture) { f.open("..") },
		"enter":        func(f *fixture) { f.press(home, enter) },
		"menu":         func(f *fixture) { f.more("Parent folder") },
	}
	for name, goUp := range ways {
		t.Run(name, func(t *testing.T) {
			f := opened(t, 100, 40, nested())
			f.press(esc)
			f.area.ShowDir([]string{"docs"})
			f.listed()
			f.lists("..", "▸ api/", "guide.md", "same.txt")
			f.open("api/")
			goUp(f)
			f.lists("..", "▾ docs/", "▾ api/", "deep.txt", "same.txt", "guide.md", "same.txt", "▸ empty/", "▸ link -> src",
				"▸ src/", "same.txt", "top.txt")
			f.isAt("docs")
			f.gone("Outside the space")

			goUp(f)
			f.see("Outside the space: /work", "deep.txt", "▸ ▱ other/")
			f.isAt("demo")
			goUp(f)
			f.see("Outside the space: /", "deep.txt", "▸ ▱ etc/")
			f.isAt("work")

			before := f.rows()
			if name != "menu" { // which offers it no more
				goUp(f)
				f.refresh()
				f.lists(before...)
			}
			f.goAt("work/demo/docs/api/deep.txt")
			f.press(enter)
			f.see("text of")
			f.listed()
			f.click("Back to space")
			f.lists(closed...)
		})
	}
}

func TestEscapeInAFolderOfTheSpaceGoesUp(t *testing.T) {
	f := opened(t, 100, 40, nested())
	f.press(esc)
	f.area.ShowDir([]string{"docs", "api"})
	f.listed()
	f.press(esc)
	f.isAt("docs/api")
	f.press(esc)
	f.isAt("docs")
}

func TestRefreshOfOpenFoldersAsksForChangesOnly(t *testing.T) {
	d := nested()
	f := opened(t, 100, 40, d)
	for _, path := range []string{"docs/api/deep.txt", "src/code.go", "docs/api/same.txt"} {
		f.goAt(path)
	}
	f.refresh()
	f.settle()
	f.server.Requests()
	f.refresh()
	asked := map[string]bool{}
	for _, r := range f.server.Requests() {
		if r.Method != api.MethodFilesList {
			if strings.HasPrefix(r.Method, "files.") {
				t.Errorf("asked %v", r)
			}
			continue
		}
		p := decode[api.FilesList]([]byte(r.Params))
		if asked[p.Path] = true; p.Revision == "" {
			t.Errorf("the whole folder %q was asked for", p.Path)
		}
	}
	if want := map[string]bool{"": true, "docs": true, "docs/api": true, "src": true}; !maps.Equal(asked, want) {
		t.Errorf("asked for %v", asked)
	}

	_, y := f.at("deep.txt")
	f.onDisk(func(d *disk) {
		for _, path := range []string{"a-new", "docs/a-new", "docs/api/a-new", "src/a-new"} {
			d.entry(d.root, path, func(e *api.FileEntry) *api.FileEntry { e.Kind = api.FileKindFile; return e })
		}
		d.marks = map[string]string{"docs": api.MarkModified, "docs/api": api.MarkModified, "docs/api/same.txt": api.MarkModified}
	})
	f.refresh()
	f.lists("..", "▾ docs/", "▾ api/", "a-new", "deep.txt", "same.txt", "a-new", "guide.md", "same.txt", "▸ empty/",
		"▸ link -> src", "▾ src/", "a-new", "code.go", "same.txt", "a-new", "same.txt", "top.txt")
	f.isAt("docs/api/same.txt")
	if _, now := f.at("deep.txt"); now != y+1 {
		t.Errorf("the marked entry moved from line %d to %d", y, now-1)
	}
	f.seeMark("▾ ▱ docs/", "•", tui.StyleWarn)
	f.seeMark("▾ ▱ api/", "•", tui.StyleWarn)
	f.seeMark("▯ same.txt", "M", tui.StyleWarn)
}

func TestOpenFoldersThatAreGoneOrCannotBeRead(t *testing.T) {
	d := nested()
	f := opened(t, 100, 40, d)
	f.goAt("docs/api/deep.txt")
	f.goAt("src/code.go")
	f.onDisk(func(d *disk) { delete(d.folders, key(d.root, "docs/api")) })
	f.refresh()
	f.see("Could not read this folder", "guide.md", "code.go")
	f.isAt("src/code.go")

	f.onDisk(func(d *disk) {
		delete(d.folders, key(d.root, "docs"))
		d.entry(d.root, "docs", func(*api.FileEntry) *api.FileEntry { return nil })
	})
	f.refresh()
	f.lists("..", "▸ empty/", "▸ link -> src", "▾ src/", "code.go", "same.txt", "same.txt", "top.txt")
	f.isAt("src/code.go")
	f.requests()
	f.refresh()
	if got := f.requests(); !slices.Equal(got, []string{api.MethodFilesList, api.MethodFilesList}) {
		t.Errorf("asked %v", got)
	}

	// The marked entry goes with its folder: no action takes the one the mark falls on.
	f.onDisk(func(d *disk) { d.entry(d.root, "src", func(*api.FileEntry) *api.FileEntry { return nil }) })
	f.refresh()
	f.press(delKey)
	f.gone("Delete")
}

func TestTheTreeStaysWhileTheAreaIsHidden(t *testing.T) {
	d := nested()
	f := opened(t, 100, 40, d)
	f.goAt("docs/api/deep.txt")
	before := f.rows()
	f.leave()
	f.gone("deep.txt")
	f.listed()
	f.lists(before...)
	f.isAt("docs/api/deep.txt")

	// A folder that was only read in part is read on.
	d.part = 1
	f.goAt("src")
	f.send(tea.KeyPressMsg(right))
	f.send(ui.AreaHidden{})
	f.area.shown = false
	f.settle()
	sp, _ := f.client.Tab()
	f.send(ui.AreaShown{Place: sp.ID})
	f.settle()
	f.see("code.go")
	if l := f.area.at.below["src"]; l == nil || l.loading || len(l.entries) != 2 {
		t.Errorf("the folder was read to %+v", l)
	}
}

func TestActionsTakeTheEntryOfItsFolder(t *testing.T) {
	const at = "docs/api/same.txt"
	others := []string{"same.txt", "docs/same.txt", "src/same.txt"}
	name := func(f *fixture, s string) {
		for range 20 {
			f.press(tea.Key{Code: tea.KeyBackspace})
		}
		f.type_(s)
		f.press(enter)
	}
	for what, tt := range map[string]struct {
		do func(f *fixture)
		in []string // what docs/api holds then
	}{
		"rename":     {func(f *fixture) { f.press(tea.Key{Code: tea.KeyF2}); name(f, "new.txt") }, []string{"new.txt", "deep.txt"}},
		"delete":     {func(f *fixture) { f.press(delKey); f.see("Delete " + at + "?"); f.press(enter) }, []string{"deep.txt"}},
		"new":        {func(f *fixture) { f.type_("n"); f.see("In the folder docs/api."); name(f, "new.txt") }, []string{"same.txt", "deep.txt", "new.txt"}},
		"new folder": {func(f *fixture) { f.type_("N"); name(f, "new.txt") }, []string{"same.txt", "deep.txt", "new.txt"}},
		"move": {func(f *fixture) {
			f.press(keyM)
			f.choose("Move")
			f.click("demo / docs")
			f.open("empty/")
			f.press(keyH)
		}, []string{"deep.txt"}},
		"delete by menu": {func(f *fixture) { f.press(keyM); f.choose("Delete"); f.press(enter) }, []string{"deep.txt"}},
	} {
		t.Run(what, func(t *testing.T) {
			f := opened(t, 100, 40, nested(), proto.CapFilesTrash)
			f.goAt(at)
			tt.do(f)
			if got := f.names("docs/api"); !slices.Equal(got, tt.in) {
				t.Errorf("docs/api holds %q, want %q", got, tt.in)
			}
			for _, other := range others {
				if _, there := f.disk.files[key(f.disk.root, other)]; !there {
					t.Errorf("%s is gone", other)
				}
			}
			if what == "move" && !slices.Equal(f.names("empty"), []string{"same.txt"}) {
				t.Errorf("empty holds %q", f.names("empty"))
			}
			if slices.Contains(tt.in, "new.txt") {
				f.isAt("docs/api/new.txt")
			}
		})
	}
}

func TestReadingAndCopyingTakeTheEntryOfItsFolder(t *testing.T) {
	const at = "docs/api/same.txt"
	f := opened(t, 100, 40, nested())
	f.goAt(at)
	f.press(enter)
	f.see("text of " + at)
	f.listed()
	f.type_("e")
	if got := f.text(); got != "text of "+at+"\n" {
		t.Errorf("edits %q", got)
	}
	f.press(esc)
	f.listed()
	f.press(ctrl('c'))
	if f.clip != "/work/demo/"+at {
		t.Errorf("copied %q", f.clip)
	}
	f.rightClick("deep.txt")
	f.choose("Copy path")
	if f.clip != "/work/demo/docs/api/deep.txt" {
		t.Errorf("copied %q", f.clip)
	}
}

func TestWhereNewEntriesGo(t *testing.T) {
	f := opened(t, 100, 40, nested())
	p := f.area.at
	goes := func(want string) {
		t.Helper()
		in, marked := p.marked().into()
		if got := strings.Trim(in.Path+"/"+marked, "/"); got != want {
			t.Errorf("into %q, want %q\n%s", got, want, strings.Join(f.screen(), "\n"))
		}
	}
	f.press(home)
	goes("")
	f.goAt("docs/api")
	goes("docs/api")
	f.goAt("docs/guide.md")
	goes("docs")
	f.goAt("empty")
	f.press(right, down) // the row that says that it is empty
	goes("empty")
	f.type_("n")
	f.see("In the folder empty.")
	f.type_("first")
	f.press(enter)
	f.isAt("empty/first")

	f.goAt("docs")
	f.press(left)
	f.type_("n") // into a closed folder, which opens
	f.type_("made")
	f.press(enter)
	f.isAt("docs/made")

	f.rightClick("..")
	f.choose("New file")
	f.see("In the top folder.")
}

func TestSelectingInSeveralFolders(t *testing.T) {
	for name, tt := range map[string]struct {
		paths, want []string
		left        string
	}{
		"same names":           {[]string{"docs/same.txt", "src/same.txt"}, []string{"docs/same.txt", "src/same.txt"}, ""},
		"a folder and in it":   {[]string{"docs/api/deep.txt", "docs/api", "docs/guide.md"}, []string{"docs/api", "docs/guide.md"}, ""},
		"twice in one another": {[]string{"docs", "docs/api", "docs/api/same.txt", "same.txt"}, []string{"docs", "same.txt"}, ""},
		"through a link":       {[]string{"link", "link/same.txt"}, []string{"link"}, "1 entries below a selected link are left out."},
	} {
		t.Run("delete "+name, func(t *testing.T) {
			f := opened(t, 100, 40, nested(), proto.CapFilesTrash)
			f.pickAt(tt.paths...)
			f.see(fmt.Sprintf("%d selected", len(tt.paths)))
			f.refresh()
			f.press(delKey)
			f.see("Delete?", tt.left)
			f.press(enter)
			if r := f.disk.removes; len(r) != 1 || !slices.Equal(r[0].Paths, tt.want) {
				t.Errorf("removed %+v, want %q", r, tt.want)
			}
		})
		t.Run("move "+name, func(t *testing.T) {
			f := opened(t, 100, 40, nested())
			f.pickAt(tt.paths...)
			f.click("Move")
			f.gone("docs/api", "same.txt")
			f.open("empty/")
			f.press(keyH)
			if m := f.disk.moves; len(m) != 1 || !slices.Equal(m[0].Paths, tt.want) || m[0].Into != "empty" {
				t.Errorf("moved %+v, want %q", m, tt.want)
			}
			if tt.left != "" && f.area.at.selected().linked != 0 {
				t.Error("the selection stays")
			}
		})
	}
	f := opened(t, 100, 40, nested())
	f.pickAt("docs/api", "docs/api/same.txt", "same.txt")
	f.click("Copy paths")
	if want := "/work/demo/docs/api\n/work/demo/docs/api/same.txt\n/work/demo/same.txt"; f.clip != want {
		t.Errorf("copied %q", f.clip)
	}
	f.press(ctrl('c'))
	if want := "/work/demo/docs/api\n/work/demo/same.txt"; f.clip != want {
		t.Errorf("copied %q", f.clip)
	}
}

func TestOfTwoWithOneNameOnlyOneIsReplaced(t *testing.T) {
	f := opened(t, 100, 40, nested())
	f.onDisk(func(d *disk) { d.folders[key(d.root, "empty")] = []api.FileEntry{file("same.txt")} })
	f.pickAt("docs/same.txt", "src/same.txt")
	f.click("Move")
	f.open("empty/")
	f.press(keyH)
	f.see("Replace?", "Already in the folder empty:")
	f.press(enter)
	f.see("Not moved", "src/same.txt: "+movedTwice[:36])
	if !slices.Contains(f.names("src"), "same.txt") {
		t.Error("the second one replaced the first")
	}
}

func TestClosingAFolderEndsTheSelectionInIt(t *testing.T) {
	f := opened(t, 100, 40, nested(), proto.CapFilesTrash)
	f.pickAt("docs/same.txt", "top.txt")
	f.click("▸ ▱ src")
	f.click("▾ ▱ src")
	f.see("2 selected")
	f.click("▾ ▱ docs")
	f.gone("selected")
	f.press(delKey)
	f.see("Delete docs?")
}

func TestDeletingAnOpenFolderMarksWhatFollows(t *testing.T) {
	for path, want := range map[string]string{"docs": "empty", "docs/api": "docs/guide.md", "src": "same.txt"} {
		for _, lacks := range [][]string{nil, {proto.CapFilesTrash}} {
			f := opened(t, 100, 40, nested(), lacks...)
			f.goAt("docs/api/deep.txt")
			f.goAt("src/code.go")
			f.goAt(path)
			f.press(delKey)
			if lacks != nil {
				f.press(enter)
			}
			f.isAt(want)
			f.refresh()
			if _, gone := f.area.at.browser.Vanished(); gone {
				t.Errorf("%s: the mark is not where the user knows", path)
			}
		}
	}
}

func TestARenamedFolderStaysOpen(t *testing.T) {
	f := opened(t, 100, 40, nested())
	f.goAt("docs/api/deep.txt")
	f.goAt("docs")
	f.onDisk(func(d *disk) {
		for at, entries := range maps.Clone(d.folders) {
			if rest, ok := strings.CutPrefix(at, key(d.root, "docs")); ok {
				d.folders[key(d.root, "docs2")+rest] = entries
			}
		}
	})
	f.press(tea.Key{Code: tea.KeyF2})
	f.type_("2")
	f.press(enter)
	f.see("▾ ▱ docs2/", "deep.txt")
	f.gone("▱ docs/")
	f.isAt("docs2")
}

func TestAMatchOpensInTheTree(t *testing.T) {
	d := nested()
	d.matches = api.FileMatches{Matches: []api.FileMatch{
		{Path: "docs/api/same.txt", Kind: api.FileKindFile}, {Path: "docs/same.txt", Kind: api.FileKindFile},
		{Path: "same.txt", Kind: api.FileKindFile},
	}}
	for i, m := range d.matches.Matches {
		f := opened(t, 100, 40, d)
		f.goAt("src/code.go")
		f.click("Find")
		f.type_("same")
		for range i {
			f.press(down)
		}
		f.press(enter)
		f.see("text of " + m.Path)
		f.listed()
		f.isAt(m.Path)
		f.see("code.go") // what was open stays
	}
}

func TestANameThatCannotBeUsedHidesNoOther(t *testing.T) {
	d := newDisk()
	d.folders[key(d.root, "")] = []api.FileEntry{dir("in")}
	d.folders[key(d.root, "in")] = []api.FileEntry{file(`a\b`), file("a⧵b")}
	f := opened(t, 100, 40, d)
	f.goAt("in")
	f.press(right)
	f.press(down) // shown with the name of the other one
	f.press(delKey)
	f.gone("Delete?")
	f.press(space)
	f.see("1 selected")
	f.press(delKey)
	f.see("These names cannot be used.")
	if len(d.removes) != 0 {
		t.Errorf("removed %+v", d.removes)
	}
}

func TestAFolderOfThousandsInTheTree(t *testing.T) {
	d := nested()
	many := make([]api.FileEntry, 8000)
	for i := range many {
		many[i] = file(fmt.Sprintf("file%05d.txt", i))
	}
	d.folders[key(d.root, "src")] = many
	d.part = 2000
	f := opened(t, 100, 30, d)
	f.goAt("docs/api/deep.txt")
	f.goAt("src")
	f.press(right)
	if l := f.area.at.below["src"]; l.loading || len(l.entries) != len(many) {
		t.Fatalf("%d entries", len(l.entries))
	}
	f.goAt("src/file07999.txt")
	f.see("file07999.txt")
	f.requests()
	start := time.Now()
	for range 20 {
		f.refresh()
	}
	if took := time.Since(start) / 20; took > time.Second {
		t.Errorf("a refresh without a change took %v", took)
	}
	f.isAt("src/file07999.txt")
	f.press(up)
	f.isAt("src/file07998.txt")
	f.goAt("src")
	f.press(left)
	f.lists("..", "▾ docs/", "▾ api/", "deep.txt", "same.txt", "guide.md", "same.txt", "▸ empty/", "▸ link -> src",
		"▸ src/", "same.txt", "top.txt")
}

func TestCopyingBetweenOpenFoldersOfMachines(t *testing.T) {
	home := t.TempDir()
	f := amongMachines(t, "one")
	f.side.Here = &ui.Here{Dialog: func(_ context.Context, _ string, folder bool, _ string) ([]string, error) {
		if folder {
			return []string{home}, nil
		}
		return []string{filepath.Join(home, "up.txt")}, nil
	}}
	for _, folder := range []string{"a", "a/in", "b"} {
		f.disks[""].Add("/srv/"+folder, clienttest.Folder)
	}
	f.disks["one"].Add("/srv/docs/into", clienttest.Folder)
	for path, content := range map[string]string{"a/same": "of a", "a/in/deep": "deep", "b/same": "of b", "same": "of top"} {
		f.disks[""].Add("/srv/"+path, content)
	}
	f.disks["one"].Add("/srv/docs/into/x", "x")
	f.refresh()
	f.pickAt("a/in", "a/in/deep", "a/same", "b/same")
	f.press(ctrl('c'))
	f.goTo("one")
	f.goAt("docs/into")
	f.press(ctrl('v'))
	f.arrives("one", "/srv/docs/into/in/deep", "deep")
	f.arrives("one", "/srv/docs/into/same", "of a")
	f.arrives("one", "/srv/docs/into/same 2", "of b")
	f.press(right)
	f.until("the list to show it", func() bool { return f.shows("same 2") })
	if one := f.disks["one"]; one.Has("/srv/docs/into/deep")+one.Has("/srv/same")+one.Has("/srv/docs/same") != "" {
		t.Error("something landed elsewhere")
	}

	f.goAt("docs/into/same 2")
	f.click("Download")
	f.until("the file here", func() bool {
		got, _ := os.ReadFile(filepath.Join(home, "same 2"))
		return string(got) == "of b"
	})
	if err := os.WriteFile(filepath.Join(home, "up.txt"), []byte("up"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.click("Upload")
	f.arrives("one", "/srv/docs/into/up.txt", "up") // beside the marked file
}

func TestIconsTakeTheirColorFromTheTheme(t *testing.T) {
	f := opened(t, 100, 40, nested())
	// The browser colors the icon of an entry by its type, with the colors of the theme.
	styles := look.Current().Kit
	for icon, color := range map[string]tui.ElementColor{
		"▱ docs/":    tui.FileTypeColor(tui.FileEntry{Name: "docs", Kind: tui.FileDir}),
		"▯ same.txt": tui.FileTypeColor(tui.FileEntry{Name: "same.txt", Kind: tui.FileRegular}),
	} {
		x, y := f.at(icon)
		cells := uv.NewScreenBuffer(100, 40)
		uv.NewStyledString(f.model.View().Content).Draw(cells, cells.Bounds())
		want := uv.NewScreenBuffer(1, 1)
		uv.NewStyledString(styles.Element(color).Render("x")).Draw(want, want.Bounds())
		if got := cells.CellAt(x, y).Style; got.Fg != want.CellAt(0, 0).Style.Fg {
			t.Errorf("%s has the color %v, want %v", icon, got.Fg, want.CellAt(0, 0).Style.Fg)
		}
	}
	for name, want := range map[string]tui.IconName{
		"main.go": look.IconCode, "README.md": look.IconText, "go.mod": look.IconSettings, ".gitignore": look.IconSettings,
		"photo.PNG": look.IconFile, "RUN.SH": look.IconCode,
	} {
		if got := iconOf(tui.FileEntry{Name: name}, false); got != want {
			t.Errorf("%s has the icon %s, want %s", name, got, want)
		}
	}
	names := slices.Collect(maps.Keys(f.area.Icons()))
	set := look.NewIcons([]string{})
	if err := set.Check(names...); err != nil {
		t.Error(err)
	}
	for _, name := range names {
		if look.Styles().WithIcons(set).Icon(name) == "" {
			t.Errorf("%s has no symbol", name)
		}
	}
}

func TestAFilterFindsWhatWasReadOfAClosedFolder(t *testing.T) {
	f := opened(t, 100, 40, nested())
	f.goAt("docs/api/deep.txt")
	f.goAt("docs")
	f.press(left)
	f.type_("/deep")
	f.press(enter)
	f.see("deep.txt")
	f.refresh()
	f.see("deep.txt")
	f.press(down, down)
	f.isAt("docs/api/deep.txt")
	f.press(esc)
	f.isAt("docs/api/deep.txt")
	f.refresh()
	f.lists("..", "▾ docs/", "▾ api/", "deep.txt", "same.txt", "guide.md", "same.txt", "▸ empty/", "▸ link -> src",
		"▸ src/", "same.txt", "top.txt")
}
