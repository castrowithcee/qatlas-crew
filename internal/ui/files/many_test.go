package files

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// movedTwice is why the server refuses the second of two entries with one name.
const movedTwice = "another entry of that name has just been moved there"

func (d *disk) moveMany(raw json.RawMessage) (any, string) {
	d.apply()
	if d.old {
		return nil, api.CodeUnknownMethod
	}
	p := decode[api.FilesMove](raw)
	d.moves = append(d.moves, p)
	root := d.rootOf(p.FilesAt)
	out := api.FilesMoved{Root: root}
	came := map[string]bool{}
	for _, path := range p.Paths {
		name := path[strings.LastIndexByte(path, '/')+1:]
		to := strings.TrimPrefix(p.Into+"/"+name, "/")
		e := api.EntryMoved{Path: path, To: to, Status: api.FileMoved}
		taken := slices.ContainsFunc(d.folders[key(root, p.Into)], func(x api.FileEntry) bool { return x.Name == name })
		switch {
		case d.stuck[path] != "":
			e.Status, e.To, e.Reason = api.FileFailed, "", d.stuck[path]
		case came[to]:
			e.Status, e.To, e.Reason = api.FileFailed, "", movedTwice
		case taken && !p.Replace:
			e.Status, e.To = api.FileExists, ""
		default:
			came[to] = true
			var moved api.FileEntry
			d.entry(root, path, func(x *api.FileEntry) *api.FileEntry { moved = *x; return nil })
			d.entry(root, to, func(*api.FileEntry) *api.FileEntry { return &moved })
			if c, ok := d.files[key(root, path)]; ok {
				delete(d.files, key(root, path))
				d.files[key(root, to)] = c
			}
		}
		out.Entries = append(out.Entries, e)
	}
	return out, ""
}

func (d *disk) removeMany(raw json.RawMessage) (any, string) {
	d.apply()
	if d.old {
		return nil, api.CodeUnknownMethod
	}
	p := decode[api.FilesRemoveMany](raw)
	d.removes = append(d.removes, p)
	root := d.rootOf(p.FilesAt)
	out := api.FilesRemoved{Root: root}
	for _, path := range p.Paths {
		e := api.EntryRemoved{Path: path, Status: api.FileGone}
		switch {
		case d.stuck[path] != "":
			e.Status, e.Reason = api.FileFailed, d.stuck[path]
		case len(d.folders[key(root, path)]) > 0 && !p.All:
			e.Status = api.FileNotEmpty
		default:
			d.entry(root, path, func(*api.FileEntry) *api.FileEntry { return nil })
			delete(d.files, key(root, path))
		}
		out.Entries = append(out.Entries, e)
	}
	return out, ""
}

var (
	space = tea.Key{Code: tea.KeySpace, Text: " "}
	keyM  = tea.Key{Code: 'm', Text: "m"}
	keyH  = tea.Key{Code: 'h', Text: "h"}
)

// ctrlClick clicks on label with ctrl held.
func (f *fixture) ctrlClick(label string) {
	f.t.Helper()
	x, y := f.at(label)
	f.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y, Mod: tea.ModCtrl})
	f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y, Mod: tea.ModCtrl})
	f.settle()
}

// choose clicks the last text that reads as label, which is that of an open menu.
func (f *fixture) choose(label string) {
	f.t.Helper()
	lines := f.screen()
	for y := len(lines) - 1; y >= 0; y-- {
		if at := strings.Index(lines[y], label); at >= 0 {
			f.tap(utf8.RuneCountInString(lines[y][:at]), y)
			f.settle()
			return
		}
	}
	f.t.Fatalf("no %q to choose\n%s", label, strings.Join(lines, "\n"))
}

// two selects main.go and notes.txt.
func two(t *testing.T) (*fixture, *disk) {
	t.Helper()
	d := demo()
	f := opened(t, 100, 30, d)
	f.ctrlClick(mainGo)
	f.ctrlClick("notes.txt")
	f.see("2 selected")
	return f, d
}

func TestSelectingByMouseAndKey(t *testing.T) {
	d := demo()
	f := opened(t, 100, 30, d)
	f.gone("[ ] •")
	f.click("Select")
	f.see("[ ] •", "Done")
	f.click("[ ] •")
	f.see("1 selected", "[x] •", "Move", "Copy paths", "Delete", "Done")
	f.gone("+ New   ⌕", "⌕ Find")
	f.click("Done")
	f.gone("1 selected", "[x] •", "[ ] •")

	f.press(tea.Key{Code: tea.KeyEnd}, space)
	f.see("1 selected", "[x]  ")
	f.press(esc)
	f.gone("selected", "[x]  ")

	f.ctrlClick(mainGo)
	f.ctrlClick("notes.txt")
	f.see("2 selected")
	f.ctrlClick(mainGo)
	f.see("1 selected")
	f.ctrlClick("notes.txt")
	f.see("[ ] •", "Done") // still selecting
	f.press(esc)
	f.gone("[ ] •")

	f.press(tea.Key{Code: 'x', Text: "x"})
	f.see("[ ] •")
	f.press(tea.Key{Code: 'x', Text: "x"})
	f.gone("[ ] •")
}

func TestASelectionIsOnlyOfWhatIsSeen(t *testing.T) {
	f, d := two(t)
	f.press(tea.Key{Code: '/', Text: "/"})
	f.gone("selected")
	f.press(esc)
	f.ctrlClick(mainGo)
	f.press(tea.Key{Code: '.', Text: "."})
	f.gone("selected")
	f.ctrlClick(mainGo)
	f.click("hidden entries")
	f.gone("selected")
	f.ctrlClick(mainGo)
	f.ctrlClick("notes.txt")
	f.onDisk(func(d *disk) { d.entry(d.root, mainGo, func(*api.FileEntry) *api.FileEntry { return nil }) })
	f.refresh()
	f.see("1 selected")
	f.press(delKey, enter)
	if len(d.removes) != 1 || !slices.Equal(d.removes[0].Paths, []string{"notes.txt"}) {
		t.Errorf("removed %+v", d.removes)
	}
}

func TestDeletingSeveral(t *testing.T) {
	for name, start := range map[string]func(f *fixture){
		"button": func(f *fixture) { f.click("Delete") },
		"key":    func(f *fixture) { f.press(delKey) },
		"menu":   func(f *fixture) { f.press(keyM); f.choose("Delete") },
		"right":  func(f *fixture) { f.rightClick("logo.png"); f.choose("Delete") },
	} {
		t.Run(name, func(t *testing.T) {
			f, d := two(t)
			f.ctrlClick("docs/")
			d.stuck = map[string]string{"main.go": "no rights"}
			start(f)
			f.see("Delete 3 entries?", "Folders hold 1 files and 0 folders.")
			f.press(esc)
			f.see("3 selected")
			start(f)
			f.press(enter)
			f.see("Not deleted", "main.go: no rights")
			f.press(enter)
			f.gone("selected", "notes.txt", "docs/")
			if len(d.removes) != 1 || !d.removes[0].All || !slices.Contains(f.names(""), "main.go") {
				t.Errorf("%+v leaves %q", d.removes, f.names(""))
			}
		})
	}
}

func TestDeletingSeveralTakesTheirBuffers(t *testing.T) {
	d := demo()
	f := opened(t, 100, 30, d)
	f.open(mainGo)
	f.click("Edit")
	f.type_("x")
	b := f.area.at.edit
	f.area.at.edit, f.area.at.file = nil, nil
	f.ctrlClick(mainGo)
	f.press(delKey)
	f.see("Delete main.go?", "Unsaved changes are lost with it.")
	f.press(enter)
	if f.area.buffers[bufferKey(b.root, b.path)] != nil {
		t.Error("the buffer stays")
	}
}

func TestMovingByEveryWay(t *testing.T) {
	for name, start := range map[string]func(f *fixture){
		"button": func(f *fixture) { f.click("Move") },
		"key":    func(f *fixture) { f.press(ctrl('x')) },
		"menu":   func(f *fixture) { f.press(keyM); f.choose("Move") },
	} {
		t.Run(name, func(t *testing.T) {
			f, d := two(t)
			start(f)
			f.see("Move 2 entries to", "docs/", "Move here", "Cancel")
			f.gone("main.go", "notes.txt", "[ ] docs")
			f.click("Cancel")
			f.see("2 selected")
			start(f)
			f.open("docs/")
			f.click("Move here")
			f.gone("Move here", "selected", "main.go")
			if len(d.moves) != 1 || d.moves[0].Into != "docs" || d.moves[0].Replace {
				t.Errorf("moves %+v", d.moves)
			}
			if !slices.Equal(f.names("docs"), []string{"guide.md", mainGo, "notes.txt"}) {
				t.Errorf("docs holds %q", f.names("docs"))
			}
		})
	}
}

func TestMovingOneEntryFromItsMenu(t *testing.T) {
	d := demo()
	f := opened(t, 100, 30, d)
	f.rightClick(mainGo)
	f.choose("Move")
	f.see("Move main.go to")
	f.press(keyH) // where it is already
	f.see("in that folder already")
	f.rightClick(mainGo)
	f.choose("Move")
	f.open("docs/")
	f.press(keyH)
	if len(d.moves) != 1 || d.moves[0].Into != "docs" || !slices.Equal(d.moves[0].Paths, []string{mainGo}) {
		t.Errorf("moves %+v", d.moves)
	}
}

func TestMovingOverWhatExists(t *testing.T) {
	for _, replace := range []bool{true, false} {
		t.Run(fmt.Sprint(replace), func(t *testing.T) {
			d := demo()
			d.folders[key(d.root, "docs")] = []api.FileEntry{file(mainGo)}
			d.stuck = map[string]string{"logo.png": "no rights"}
			f := opened(t, 100, 30, d)
			f.ctrlClick(mainGo)
			f.ctrlClick("notes.txt")
			f.ctrlClick("logo.png")
			f.click("Move")
			f.open("docs/")
			f.click("Move here")
			f.see("Replace?", "Already in the folder docs:", "logo.png: no rights")
			if !slices.Contains(f.names("docs"), "notes.txt") {
				t.Errorf("the others did not move: %q", f.names("docs"))
			}
			if !replace {
				f.click("Skip")
				if len(d.moves) != 1 || !slices.Contains(f.names(""), mainGo) {
					t.Errorf("moves %+v", d.moves)
				}
				return
			}
			f.press(enter)
			if len(d.moves) != 2 || !d.moves[1].Replace || !slices.Equal(d.moves[1].Paths, []string{mainGo}) ||
				slices.Contains(f.names(""), mainGo) {
				t.Errorf("moves %+v", d.moves)
			}
		})
	}
}

func TestAnOlderServerSaysSo(t *testing.T) {
	f, d := two(t)
	d.old = true
	f.press(delKey, enter)
	f.see("too old, update it")
	f.ctrlClick(mainGo)
	f.click("Move")
	f.open("docs/")
	f.click("Move here")
	f.see("too old, update it")
}

func TestCopyingPaths(t *testing.T) {
	f, _ := two(t)
	want := "/work/demo/main.go\n/work/demo/notes.txt"
	for _, copyThem := range []func(){
		func() { f.click("Copy paths") },
		func() { f.press(ctrl('c')) },
		func() { f.press(keyM); f.choose("Copy paths") },
	} {
		f.clip = ""
		copyThem()
		if f.clip != want {
			t.Errorf("copied %q", f.clip)
		}
		f.see("2 selected")
	}
}

func TestThePathOfTheOpenFile(t *testing.T) {
	f := opened(t, 100, 30, demo())
	f.open(mainGo)
	for _, copyIt := range []func(){
		func() { f.click("Copy path") },
		func() { f.press(tea.Key{Code: 'c', Text: "c"}) },
	} {
		f.clip = ""
		copyIt()
		if f.clip != "/work/demo/main.go" {
			t.Errorf("copied %q", f.clip)
		}
	}
	for _, insert := range []func(){
		func() { f.click("Insert path") },
		func() { f.press(tea.Key{Code: 'i', Text: "i"}) },
	} {
		if f.area.at.file == nil || !f.shows("Insert path") {
			f.click("Files") // the pane has the keyboard after inserting
		}
		f.methods()
		insert()
		if got := f.methods(); !slices.Contains(got, api.MethodPanePaste) {
			t.Errorf("asked %v", got)
		}
	}
}

func TestDrawingTheHeadKeepsTheScrolling(t *testing.T) {
	d := demo()
	var many []api.FileEntry
	for i := range 80 {
		many = append(many, file(fmt.Sprintf("f%02d", i)))
	}
	d.folders[key(d.root, "")] = many
	f := opened(t, 240, 24, d) // wide, where one drawing of the status line is as high as the other
	f.press(tea.Key{Code: tea.KeyEnd})
	f.screen() // the program draws after every key
	for range 5 {
		f.press(tea.Key{Code: tea.KeyUp})
		f.screen()
	}
	before := strings.Join(f.screen(), "\n")
	for range 3 {
		if after := strings.Join(f.screen(), "\n"); after != before {
			t.Fatalf("drawing moved the list:\n%s\nthen:\n%s", before, after)
		}
	}
	f.see("f79", "f74")
}

func TestTheSelectionOnScreen(t *testing.T) {
	f, _ := two(t)
	f.snapshot("selection")
}
