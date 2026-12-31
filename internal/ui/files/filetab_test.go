package files

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// cmdDisk has a second file named main.go.
func cmdDisk() *disk {
	d := demo()
	d.folders[key(d.root, "docs")] = []api.FileEntry{file("guide.md"), file(mainGo)}
	d.files[key(d.root, "docs/main.go")] = text("package docs\n")
	return d
}

func (f *fixture) tabs() (out []string) {
	sp, _ := f.client.Tab()
	for _, t := range sp.Tabs {
		if t.Kind == state.KindFile {
			out = append(out, ui.TabName(f.client, sp, t))
		}
	}
	return out
}

func (f *fixture) wantTabs(want ...string) {
	f.t.Helper()
	if got := f.tabs(); strings.Join(got, ", ") != strings.Join(want, ", ") {
		f.t.Errorf("tabs %q, want %q", got, want)
	}
}

func TestTwoFilesAreEditedOnTheirOwn(t *testing.T) {
	d := cmdDisk()
	f := editing(t, 140, 24, d, mainGo)
	f.type_("one ")
	f.listed()
	f.open("docs/")
	f.click("guide.md")
	f.press(tea.Key{Code: 'e', Text: "e"})
	f.see("● main.go", "▯ guide.md")
	f.type_("two ")
	if f.text() != "two # Guide\n" || len(f.opened) != 2 {
		t.Fatalf("the second editor holds %q", f.text())
	}
	first, second := f.opened[0], f.opened[1]
	f.press(save)
	if first.Unsaved() == ui.WorkNone || second.Unsaved() != ui.WorkNone || len(d.written) != 1 || d.written[0].Path != "docs/guide.md" {
		t.Errorf("states %v and %v, written %+v", first.Unsaved(), second.Unsaved(), d.written)
	}
	f.gone("● guide.md")

	// Side by side both show, and what is typed goes to one of them.
	sp, tab := f.client.Tab()
	f.client.Act(api.MethodStackSplitTab, api.StackSplitTab{Tab: tab.ID, Stack: tab.Stack, Direction: api.Right})
	f.settle()
	f.see("two # Guide")
	f.click("● main.go")
	f.see("one package main", "two # Guide")
	f.snapshot("two_files")
	f.type_("x")
	f.onDisk(func(d *disk) { d.files[key(d.root, mainGo)] = text("package other\n") })
	f.send(tickMsg{first.beat}, tickMsg{second.beat})
	f.settle()
	if first.buf.disk == nil || second.buf.disk != nil {
		t.Error("a change on disk is not told for its file alone")
	}
	if f.wantTabs(mainGo, "guide.md"); len(sp.Tabs) != 4 {
		t.Errorf("%d tabs", len(sp.Tabs))
	}
}

func TestAnOpenFileIsNotOpenedTwice(t *testing.T) {
	f := editing(t, 140, 24, cmdDisk(), mainGo)
	f.type_("mine ")
	f.listed()
	f.open(mainGo)
	f.see("mine package main")
	f.listed()
	f.type_("e")
	f.see("mine package main")
	f.listed()
	f.press(enter)
	f.see("mine package main")
	if len(f.opened) != 1 {
		t.Errorf("%d times", len(f.opened))
	}
	// From a folder above it is the same file.
	f.listed()
	f.more("Parent folder")
	f.open("▯ main.go")
	f.see("mine package main")
	f.wantTabs(mainGo)

	// One of the same name is told from it.
	f.listed()
	f.click("Back to space")
	f.goAt("docs/main.go")
	f.press(enter)
	f.see("package docs")
	f.wantTabs("main.go · demo", "main.go · docs")
}

func TestClosingAFileAsksAboutItsChanges(t *testing.T) {
	d := demo()
	f := editing(t, 100, 24, d, mainGo)
	f.type_("mine ")
	f.click("×")
	f.see("Close tab?", "Unsaved changes are kept as a draft.")
	f.press(esc)
	f.see("mine package main")
	f.click("×")
	f.press(enter)
	f.wantTabs()
	if w := d.drafts[key(d.root, mainGo)]; !strings.HasPrefix(w.Text, "mine ") {
		t.Fatalf("draft %+v", w)
	}

	// The file tells of them when it opens again.
	f.listed()
	f.open(mainGo)
	f.see("Unsaved changes are kept as a draft.", "● main.go")
	f.click("Edit")
	f.click(" Restore ")
	f.see("mine package main")
	f.gone("goes on with them")

	lost := demo()
	lost.noDrafts = true
	g := editing(t, 100, 24, lost, mainGo)
	g.type_("mine ")
	g.click("×")
	g.see("Unsaved changes will be lost.")
	g.press(enter)
	g.wantTabs()

	h := opened(t, 100, 24, demo())
	h.open(mainGo)
	h.click("×") // nothing to ask
	h.wantTabs()
}

// The file of an open tab gets another name, or goes: the text stays, and nothing is written unasked.
func TestAnOpenFileIsRenamedOrDeleted(t *testing.T) {
	for name, remove := range map[string]func(f *fixture){
		"renamed": func(f *fixture) { f.press(f2, tea.Key{Code: 'x', Text: "x"}, enter) },
		"deleted": func(f *fixture) { f.press(delKey, enter) },
		"trashed": func(f *fixture) { f.press(delKey) },
		"moved": func(f *fixture) {
			f.press(tea.Key{Code: 'm', Text: "m"})
			f.choose("Move")
			f.open("docs/")
			f.press(keyH)
		},
	} {
		t.Run(name, func(t *testing.T) {
			d := demo()
			var lacks []string
			if name == "deleted" {
				lacks = append(lacks, proto.CapFilesTrash)
			}
			f := editing(t, 100, 30, d, mainGo, lacks...)
			f.type_("mine ")
			f.pause()
			f.listed()
			f.click("▯ main.go  ")
			remove(f)
			if _, there := d.files[key(d.root, mainGo)]; there {
				t.Fatal("the file is still there")
			}
			f.click("● main.go")
			f.see("mine package main", "No longer there", "Create again")
			if len(d.written) != 0 || len(d.drafts) != 1 {
				t.Errorf("written %v, drafts %v", d.written, d.drafts)
			}
			f.press(save)
			f.see("File gone")
			f.click(" Create again ")
			f.see("Saved.")
			if got := d.files[key(d.root, mainGo)].Text; !strings.HasPrefix(got, "mine ") {
				t.Errorf("the file holds %q", got)
			}
		})
	}
}

// restored starts with the tab of a file, as after a restart.
func restored(t *testing.T, d *disk) *fixture {
	t.Helper()
	f := start(t, 100, 24, d)
	f.server.Change(func(s *state.Session) {
		id, err := s.NewTabOf(state.Content{Kind: state.KindFile, Dir: d.root, Path: mainGo}, s.Spaces[0].ID, "", "", "")
		if err == nil {
			err = s.SelectTab("c1", id)
		}
		if err != nil {
			t.Error(err)
		}
	})
	f.settle()
	return f
}

func TestAFileThatIsGoneAfterARestart(t *testing.T) {
	d := demo()
	delete(d.files, key(d.root, mainGo))
	f := restored(t, d)
	f.see("This file is gone.")
	f.gone("Edit")
	f.click("×")
	f.wantTabs()

	// What was not saved of it can still be had.
	d.drafts = map[string]api.DraftWrite{key(d.root, mainGo): {Text: "mine", Revision: "1"}}
	f = restored(t, d)
	f.see("This file is gone.", "Unsaved changes are kept as a draft.", "● main.go")
	f.click("Edit")
	f.see("mine", "Create again", "Discard")
	f.click("Create again")
	f.see("Saved.")
	if got := d.files[key(d.root, mainGo)].Text; got != "mine" || len(d.drafts) != 0 {
		t.Errorf("the file holds %q, drafts %v", got, d.drafts)
	}
}

// A file that only sudo can read asks for nothing by itself after a restart: the user may be typing elsewhere.
func TestAFileOfRootAfterARestart(t *testing.T) {
	d := demo()
	f := start(t, 100, 24, d)
	s := &fakeSudo{d: d}
	f.server.Answer(api.MethodSudoStart, s.start)
	f.server.Answer(api.MethodSudoAnswer, s.answer)
	f.server.Answer(api.MethodFilesRead, func(raw json.RawMessage) (any, string) {
		if code := s.refuse(decode[api.FilesRead](raw).Sudo); code != "" {
			return nil, code
		}
		return d.read(raw)
	})
	f.server.Change(func(s *state.Session) {
		id, _ := s.NewTabOf(state.Content{Kind: state.KindFile, Dir: d.root, Path: mainGo}, s.Spaces[0].ID, "", "", "")
		_ = s.SelectTab("c1", id)
	})
	f.settle()
	f.refresh()
	f.see("Could not read the file", "Use sudo")
	f.rule()
	f.gone("Password for sudo")
	f.click("Use sudo")
	f.see("Password for sudo")
	f.type_(typed)
	f.press(enter)
	f.see("package main")
	f.gone("Use sudo")
	f.rule()
}

// The same file in two spaces has one editor, so that neither writes over the draft of the other.
func TestAFileIsEditedInOneTabAtATime(t *testing.T) {
	d := demo()
	f := editing(t, 100, 24, d, mainGo)
	f.type_("mine ")
	first, _ := f.client.Tab()
	f.client.Act(api.MethodSpaceCreate, api.SpaceCreate{Name: "other", Focus: true})
	f.settle()
	f.listed()
	f.open(mainGo)
	if sp, _ := f.client.Tab(); sp.ID == first.ID || len(f.opened) != 2 {
		t.Fatal("the tab of another space is taken")
	}
	f.see("Unsaved changes are kept as a draft.")
	f.click("Edit")
	if sp, _ := f.client.Tab(); sp.ID != first.ID {
		t.Error("the editor of the other tab does not show")
	}
	f.see("mine package main")
	if w := d.drafts[key(d.root, mainGo)]; !strings.HasPrefix(w.Text, "mine ") {
		t.Errorf("draft %+v", w)
	}
}

func TestAMatchMovesInTheOpenEditor(t *testing.T) {
	d := demo()
	d.files[key(d.root, mainGo)] = text(strings.Repeat("filler\n", 40) + "needle\n")
	d.matches = api.FileMatches{Matches: []api.FileMatch{{Path: mainGo, Kind: api.FileKindFile, Line: 41, Text: "needle"}}}
	f := editing(t, 100, 24, d, mainGo)
	f.type_("x")
	for _, line := range []int{41, 3} {
		f.onDisk(func(d *disk) { d.matches.Matches[0].Line = line })
		f.listed()
		f.press(tea.Key{Code: 'f', Text: "f"})
		f.type_("n")
		f.press(enter)
		f.press(enter)
		if at, _ := f.editor().editor.Position(); at != line || f.editor().work() == ui.WorkNone {
			t.Errorf("the cursor is in line %d, want %d", at, line)
		}
		f.listed()
		f.press(esc)
	}
}

func TestAFileInTheNarrowView(t *testing.T) {
	f := opened(t, 100, 20, demo())
	f.send(tea.WindowSizeMsg{Width: 44, Height: 20})
	f.settle()
	f.open(mainGo)
	f.see("package main", "‹ Files", "Edit")
	f.snapshot("file_narrow")
	f.click("Edit")
	f.type_("x")
	f.see("● main.go")
	f.click("‹ Files")
	f.see("notes.txt", "‹ Terminal")
	f.open("▯ main.go")
	f.see("xpackage main")
	f.press(undo, esc, esc) // closes the editor, then goes back
	f.see("notes.txt")
}

// Everything goes by tapping.
func TestTheNarrowFilesWindow(t *testing.T) {
	for _, width := range []int{39, 64} {
		f := roaming(t, "", demo(), api.Dirs{Path: "/work/demo"})
		f.send(tea.WindowSizeMsg{Width: width, Height: 24})
		f.settle()
		f.see("Places ▾", "Back to the space")
		f.snapshot("window_narrow_" + strconv.Itoa(width))

		x, y := f.find("notes.txt")
		f.send(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
		f.see("Rename") // the menu of a right-click, after a long press
		f.send(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x, Y: y})
		f.press(esc)

		f.open("docs")
		f.see("guide.md")
		f.click("↑")
		f.see("notes.txt")
		f.open(mainGo)
		f.see("package main", "‹ Files", "Edit", "Back to the space")
		f.click("‹ Files")
		f.see("notes.txt")
		f.gone("‹ Files")
		f.click("Back to the space")
		f.gone("Places ▾")
	}
}
