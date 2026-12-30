package files

import (
	"encoding/json"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

func TestDeleteToTheTrashAndUndo(t *testing.T) {
	for _, size := range []struct {
		name          string
		width, height int
	}{{"trash", 100, 24}, {"trash_narrow", 40, 20}} {
		t.Run(size.name, func(t *testing.T) {
			f := opened(t, size.width, size.height, demo())
			j := journaled(f)
			f.click("notes.txt")
			f.press(delKey)
			f.has("notes.txt", false)
			f.see("notes.txt moved to the trash", "Undo")
			f.gone("Delete?")
			f.snapshot(size.name)
			f.click("Undo")
			f.has("notes.txt", true)
			f.see("Undone")
			if len(j.asked) != 1 || len(f.disk.removes) != 0 {
				t.Errorf("asked %+v, removed %+v", j.asked, f.disk.removes)
			}
		})
	}
}

// Deleting stands in one row with the other changes.
func TestUndoTakesBackDeletingInTurn(t *testing.T) {
	f := opened(t, 100, 24, demo())
	journaled(f)
	f.renameTo("main.go", "new.go")
	f.click("new.go")
	f.press(delKey)
	f.has("new.go", false)
	f.press(ctrl('z'))
	f.has("new.go", true)
	f.press(ctrl('z'))
	f.has("main.go", true)
}

func TestDeletingSeveralToTheTrash(t *testing.T) {
	f, d := two(t)
	journaled(f)
	f.ctrlClick("docs/")
	d.stuck = map[string]string{"main.go": "it is read-only"}
	f.press(delKey)
	f.see("Not deleted", "main.go: it is read-only", "2 entries moved to the trash")
	f.press(enter)
	f.gone("selected", "notes.txt", "docs/")
	f.press(ctrl('z'))
	f.has("notes.txt", true)
	f.has("docs", true)
	if len(d.trashes) != 1 || len(d.trashes[0].Paths) != 3 || len(d.removes) != 0 {
		t.Errorf("%+v %+v", d.trashes, d.removes)
	}
}

func TestDeletingThroughALinkSaysWhatIsLeftOut(t *testing.T) {
	f := opened(t, 100, 40, nested())
	f.pickAt("link", "link/same.txt")
	f.press(delKey)
	f.see("1 entries below a selected link are left out.")
	if r := f.disk.trashes; len(r) != 1 || !slices.Equal(r[0].Paths, []string{"link"}) {
		t.Errorf("%+v", r)
	}
}

func TestNoTrashAsksBeforeDeletingForGood(t *testing.T) {
	for _, answer := range []string{"Delete", "Cancel"} {
		t.Run(answer, func(t *testing.T) {
			f, d := two(t)
			f.ctrlClick("docs/")
			d.stuck = map[string]string{"main.go": "it is read-only"}
			d.noTrash = map[string]string{"docs": "the file system has no trash", "notes.txt": "the file system has no trash"}
			f.press(delKey)
			f.see("Delete for good?", "No trash takes 2 entries: the file system has no", "Delete them for good?", "Folders hold 1 files and 0 folders.",
				"Not deleted:", "main.go: it is read-only")
			f.has("docs", true)
			if len(d.removes) != 0 {
				t.Fatalf("removed %+v", d.removes)
			}
			d.stuck = nil
			if answer == "Delete" {
				f.press(enter)
			} else {
				f.click("Cancel")
			}
			f.has("docs", answer == "Cancel")
			f.has("main.go", true)
			f.gone("moved to the trash")
		})
	}
}

func TestDeletingAnOpenFileAndUndoLeaveItsText(t *testing.T) {
	d := demo()
	f := editing(t, 100, 30, d, mainGo)
	journaled(f)
	f.type_("mine ")
	f.pause()
	f.listed()
	f.click("▯ main.go  ")
	f.press(delKey)
	f.has(mainGo, false)
	f.press(ctrl('z'))
	f.has(mainGo, true)
	f.click("● main.go")
	f.see("mine package main")
	if len(d.written) != 0 || len(d.drafts) != 1 {
		t.Errorf("written %v, drafts %v", d.written, d.drafts)
	}
	f.press(save)
	f.see("Saved.")
}

func TestTrashFromTheMenu(t *testing.T) {
	for name, open := range map[string]func(*fixture){
		"entry":     func(f *fixture) { f.rightClick(mainGo) },
		"parent":    func(f *fixture) { f.rightClick("..") },
		"key":       func(f *fixture) { f.press(tea.Key{Code: 'm', Text: "m"}) },
		"selection": func(f *fixture) { f.ctrlClick(mainGo); f.rightClick(mainGo) },
		"actions":   func(f *fixture) { f.click("Actions"); f.type_("trash") },
	} {
		for _, lacks := range [][]string{nil, {proto.CapFilesTrash}} {
			t.Run(name, func(t *testing.T) {
				f := opened(t, 100, 40, demo(), lacks...)
				f.server.Answer(api.MethodTrashList, func(json.RawMessage) (any, string) {
					return api.Trash{Entries: []api.TrashEntry{{Name: "gone.txt", Kind: api.FileKindFile}}, Total: 1}, ""
				})
				open(f)
				if f.click("⌫ Trash"); lacks != nil {
					f.see("Update needed", "The trash needs a newer version of qcrew.")
					return
				}
				f.see("Search the trash", "gone.txt")
			})
		}
	}
}

func TestDeletingOnAnotherMachine(t *testing.T) {
	f := amongMachines(t, "one")
	d := newDisk()
	d.root = "/srv"
	d.folders[key("/srv", "")] = []api.FileEntry{file("a.txt"), file("b.txt")}
	f.goTo("one")
	there := f.servers["one"]
	there.Answer(api.MethodFilesList, d.list)
	there.Answer(api.MethodTrashList, func(json.RawMessage) (any, string) { return api.Trash{}, "" })
	journalOn(there, d)
	f.refresh()
	f.click("a.txt")
	f.press(delKey)
	f.see("a.txt moved to the trash")
	if len(d.trashes) != 1 || d.trashes[0].Root != "/srv" {
		t.Fatalf("%+v", d.trashes)
	}
	f.click("Undo")
	f.see("Undone", "a.txt")
	f.rightClick("a.txt")
	f.click("⌫ Trash")
	f.see("Trash on one", "The trash of one is empty.")
}

// A key that is held repeats faster than the server answers.
func TestDeletePressedTwiceTakesOneEntry(t *testing.T) {
	f := opened(t, 100, 24, demo())
	f.click("logo.png")
	f.send(tea.KeyPressMsg(delKey), tea.KeyPressMsg(delKey))
	f.settle()
	f.has("logo.png", false)
	f.has(mainGo, true)
	f.gone("Not deleted")
	if len(f.disk.trashes) != 1 {
		t.Errorf("%+v", f.disk.trashes)
	}
}
