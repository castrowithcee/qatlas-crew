package files

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// journal is what the imitated server can take back. Its fields are changed only in answers.
type journal struct {
	d     *disk
	n     int
	does  map[string][]api.EntryUndone // what an undo of each change says
	asked []api.FilesUndo
	// say changes the answer to the next undo, silent keeps it back.
	say    func([]api.EntryUndone) []api.EntryUndone
	silent bool
}

// journaled has the server name its changes and take them back.
func journaled(f *fixture) *journal { return journalOn(f.server, f.disk) }

func journalOn(s *clienttest.Server, d *disk) *journal {
	j := &journal{d: d, does: map[string][]api.EntryUndone{}}
	s.Answer(api.MethodFilesCreate, func(raw json.RawMessage) (any, string) {
		out, code := d.create(raw)
		made := out.(api.FileCreated)
		made.Undo = j.keep(api.EntryUndone{Path: decode[api.FilesCreate](raw).Path, Status: api.FileUndone})
		return made, code
	})
	s.Answer(api.MethodFilesRename, func(raw json.RawMessage) (any, string) {
		out, code := d.rename(raw)
		named := out.(api.FileRenamed)
		named.Undo = j.keep(api.EntryUndone{Path: named.Path, Status: api.FileUndone, To: decode[api.FilesRename](raw).Path})
		return named, code
	})
	s.Answer(api.MethodFilesMove, func(raw json.RawMessage) (any, string) {
		out, code := d.moveMany(raw)
		moved := out.(api.FilesMoved)
		var back []api.EntryUndone
		for _, e := range moved.Entries {
			if e.Status == api.FileMoved {
				back = append(back, api.EntryUndone{Path: e.To, Status: api.FileUndone, To: e.Path})
			}
		}
		if len(back) > 0 {
			moved.Undo = j.keep(back...)
		}
		return moved, code
	})
	s.Answer(api.MethodFilesTrash, func(raw json.RawMessage) (any, string) {
		out, code := d.trash(raw)
		went := out.(api.FilesTrashed)
		var back []api.EntryUndone
		for _, e := range went.Entries {
			if e.Status == api.FileTrashed {
				back = append(back, api.EntryUndone{Path: e.Path, Status: api.FileUndone, To: e.Path})
			}
		}
		if len(back) > 0 {
			went.Undo = j.keep(back...)
		}
		return went, code
	})
	s.Answer(api.MethodFilesUndo, j.undo)
	return j
}

func (j *journal) keep(entries ...api.EntryUndone) string {
	j.n++
	id := fmt.Sprint("u", j.n)
	j.does[id] = entries
	return id
}

func (j *journal) undo(raw json.RawMessage) (any, string) {
	p := decode[api.FilesUndo](raw)
	j.asked = append(j.asked, p)
	if j.silent {
		return clienttest.Silent, ""
	}
	entries, ok := j.does[p.Undo]
	if !ok {
		return nil, api.CodeNotFound
	}
	if j.say != nil {
		entries = j.say(slices.Clone(entries))
		j.say = nil
	}
	root := j.d.root
	for _, e := range entries {
		if e.Status != api.FileUndone {
			continue
		}
		if e.To == e.Path {
			j.d.unbin(root, e.Path)
			continue
		}
		var moved api.FileEntry
		j.d.entry(root, e.Path, func(x *api.FileEntry) *api.FileEntry { moved = *x; return nil })
		if e.To == "" {
			delete(j.d.files, key(root, e.Path))
			continue
		}
		moved.Name = e.To[strings.LastIndexByte(e.To, '/')+1:]
		j.d.entry(root, e.To, func(*api.FileEntry) *api.FileEntry { return &moved })
		if c, ok := j.d.files[key(root, e.Path)]; ok {
			delete(j.d.files, key(root, e.Path))
			j.d.files[key(root, e.To)] = c
		}
	}
	return api.FilesUndone{Root: root, Entries: entries}, ""
}

func (f *fixture) newFileCalled(name string) {
	f.t.Helper()
	f.press(tea.Key{Code: 'n', Text: "n"})
	f.type_(name)
	f.press(enter)
}

func (f *fixture) renameTo(from, to string) {
	f.t.Helper()
	f.click(from)
	f.press(tea.Key{Code: tea.KeyF2})
	for range len(from) {
		f.press(tea.Key{Code: tea.KeyBackspace})
	}
	f.type_(to)
	f.press(enter)
}

func (f *fixture) has(name string, want bool) {
	f.t.Helper()
	if got := slices.Contains(f.names(""), name); got != want {
		f.t.Fatalf("%q there: %v, want %v in %q", name, got, want, f.names(""))
	}
}

func TestUndoByTheHintAndTheKey(t *testing.T) {
	for _, size := range []struct {
		name          string
		width, height int
	}{{"undo", 100, 24}, {"undo_narrow", 40, 20}} {
		t.Run(size.name, func(t *testing.T) {
			f := opened(t, size.width, size.height, demo())
			j := journaled(f)
			f.newFileCalled("new.txt")
			f.see("new.txt created", "Undo")
			f.snapshot(size.name)
			f.click("Undo")
			f.has("new.txt", false)
			f.see("Undone")
			f.gone("new.txt created")
			if len(j.asked) != 1 || j.asked[0] != (api.FilesUndo{Undo: "u1"}) {
				t.Errorf("asked %+v", j.asked)
			}
		})
	}
}

func TestUndoTakesBackOneAfterAnother(t *testing.T) {
	f := opened(t, 100, 24, demo())
	j := journaled(f)
	f.newFileCalled("one.txt")
	f.renameTo("one.txt", "two.txt")
	f.see("one.txt renamed to two.txt")
	f.press(ctrl('z'))
	f.has("one.txt", true)
	f.has("two.txt", false)
	f.press(ctrl('z'))
	f.has("one.txt", false)
	f.press(ctrl('z'))
	f.see("Nothing to undo")
	if len(j.asked) != 2 || j.asked[0].Undo != "u2" || j.asked[1].Undo != "u1" {
		t.Errorf("asked %+v", j.asked)
	}
}

func TestOnlyOneUndoRunsAtATime(t *testing.T) {
	f := opened(t, 100, 24, demo())
	j := journaled(f)
	f.newFileCalled("one.txt")
	f.newFileCalled("two.txt")
	j.silent = true
	f.press(ctrl('z'), ctrl('z'))
	f.settle()
	if len(j.asked) != 1 {
		t.Errorf("asked %+v", j.asked)
	}
}

func TestUndoOfAMove(t *testing.T) {
	f := opened(t, 100, 24, demo())
	journaled(f)
	f.rightClick("main.go")
	f.click("Move")
	f.open("docs/")
	f.click("Move here")
	f.see("main.go moved to docs")
	f.press(ctrl('z'))
	f.has("main.go", true)
}

func TestNoHintFromAServerWithoutUndo(t *testing.T) {
	d := demo()
	f := start(t, 100, 24, d, proto.CapFilesUndo)
	f.listed()
	j := journaled(f) // which names a change all the same
	f.newFileCalled("new.txt")
	f.gone("new.txt created", "Undo")
	f.press(ctrl('z'))
	f.see("Nothing to undo")
	if len(j.asked) != 0 {
		t.Errorf("asked %+v", j.asked)
	}
}

func TestUndoNamesWhatStaysAndCanTryAgain(t *testing.T) {
	f := opened(t, 100, 24, demo())
	j := journaled(f)
	f.newFileCalled("new.txt")
	stays := func(e []api.EntryUndone) []api.EntryUndone {
		e[0].Status, e[0].Reason = api.FileKept, "it has changed since"
		return e
	}
	j.say = stays
	f.press(ctrl('z'))
	f.see("Not undone", "new.txt: it has changed since")
	f.press(enter)
	f.press(ctrl('z'))
	f.has("new.txt", false)
	if len(j.asked) != 2 || j.asked[1].Undo != "u1" {
		t.Errorf("asked %+v", j.asked)
	}
}

func TestUndoGivesUpWhatStaysTwice(t *testing.T) {
	f := opened(t, 100, 24, demo())
	j := journaled(f)
	f.newFileCalled("one.txt")
	f.newFileCalled("two.txt")
	for range 2 {
		j.say = func(e []api.EntryUndone) []api.EntryUndone {
			e[0].Status, e[0].Reason = api.FileKept, "it has changed since"
			return e
		}
		f.press(ctrl('z'))
		f.press(enter)
	}
	f.press(ctrl('z'))
	f.has("one.txt", false)
}

func TestUndoSaysThatTheReplacedFileStaysGone(t *testing.T) {
	f := opened(t, 100, 24, demo())
	j := journaled(f)
	f.renameTo("main.go", "new.go")
	j.say = func(e []api.EntryUndone) []api.EntryUndone { e[0].Replaced = true; return e }
	f.press(ctrl('z'))
	f.see("Undone. Replaced and gone: new.go")
}

func TestUndoAsksBeforeDeletingForGood(t *testing.T) {
	for _, answer := range []string{"Delete", "Cancel"} {
		t.Run(answer, func(t *testing.T) {
			f := opened(t, 100, 24, demo())
			j := journaled(f)
			f.newFileCalled("new.txt")
			j.say = func(e []api.EntryUndone) []api.EntryUndone { e[0].Status = api.FileNoTrash; return e }
			f.press(ctrl('z'))
			f.see("No trash takes new.txt", "Delete for good?")
			f.has("new.txt", true)
			if answer == "Delete" {
				f.press(enter) // the first choice
			} else {
				f.click("Cancel")
			}
			f.has("new.txt", answer == "Cancel")
			want := []api.FilesUndo{{Undo: "u1"}}
			if answer == "Delete" {
				want = append(want, api.FilesUndo{Undo: "u1", Delete: true})
			}
			if !slices.Equal(j.asked, want) {
				t.Errorf("asked %+v", j.asked)
			}
			f.press(ctrl('z'))
			f.see("Nothing to undo")
		})
	}
}

func TestUndoLeavesAnOpenFileItsText(t *testing.T) {
	d := demo()
	f := editing(t, 100, 24, d, "main.go")
	j := journaled(f)
	f.press(tea.Key{Code: 'X', Text: "X"}, ctrl('z'))
	if len(j.asked) != 0 {
		t.Fatalf("ctrl+z in the editor asked %+v", j.asked)
	}
	f.press(tea.Key{Code: 'Y', Text: "Y"})
	f.pause()
	text := f.text()
	f.click("▱ Files")
	f.click("▯ main.go         M") // the row, the tab is named so too
	f.press(tea.Key{Code: tea.KeyF2})
	for range len("main.go") {
		f.press(tea.Key{Code: tea.KeyBackspace})
	}
	f.type_("new.go")
	f.press(enter)
	f.has("new.go", true)
	f.press(ctrl('z'))
	f.has("main.go", true)
	f.open("main.go")
	if got := f.text(); got != text {
		t.Errorf("the editor holds %q, want %q", got, text)
	}
}

func TestHintWithUndoEnds(t *testing.T) {
	f := opened(t, 100, 24, demo())
	journaled(f)
	f.newFileCalled("new.txt")
	f.see("new.txt created")
	f.send(f.ends...)
	f.gone("new.txt created")
	f.press(ctrl('z'))
	f.has("new.txt", false)
}

// The hint belongs to the machine that made the change, also while another one shows.
func TestUndoOnAnotherMachine(t *testing.T) {
	f := amongMachines(t, "one")
	d := newDisk()
	d.root = "/srv"
	d.folders[key("/srv", "")] = []api.FileEntry{file("a.txt")}
	f.goTo("one")
	f.servers["one"].Answer(api.MethodFilesList, d.list)
	j := journalOn(f.servers["one"], d)
	f.refresh()
	f.renameTo("a.txt", "b.txt")
	f.see("a.txt renamed to b.txt")
	f.click("demo ")
	f.until("this machine", func() bool { return f.all.Selected().Target == "" })
	f.see("a.txt renamed to b.txt on one")
	f.press(ctrl('z')) // which is about this machine alone
	if len(j.asked) != 0 {
		t.Fatalf("asked %+v", j.asked)
	}
	f.click("Undo")
	f.until("the undo", func() bool { return f.shows("Undone") })
	if len(j.asked) != 1 || j.asked[0] != (api.FilesUndo{Undo: "u1"}) {
		t.Errorf("asked %+v", j.asked)
	}
}

func TestUndoEndsWithTheConnection(t *testing.T) {
	f := amongMachines(t, "one")
	d := newDisk()
	d.root = "/srv"
	d.folders[key("/srv", "")] = []api.FileEntry{file("a.txt")}
	f.goTo("one")
	f.servers["one"].Answer(api.MethodFilesList, d.list)
	j := journalOn(f.servers["one"], d)
	f.refresh()
	f.renameTo("a.txt", "b.txt")
	old := f.servers["one"]
	old.Close()
	f.until("a new connection", func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.servers["one"] != old && f.all.Selected().State == machines.Connected
	})
	f.gone("a.txt renamed to b.txt")
	f.press(ctrl('z'))
	if len(j.asked) != 0 {
		t.Errorf("asked %+v", j.asked)
	}
}

// What goes to another file system is copied there and is not part of the undo.
func TestUndoOfAMoveThatWentPartlyElsewhere(t *testing.T) {
	f := opened(t, 100, 30, demo())
	j := journaled(f)
	f.server.Answer(api.MethodFilesMove, func(json.RawMessage) (any, string) {
		return api.FilesMoved{Root: f.disk.root, Undo: j.keep(), Entries: []api.EntryMoved{
			{Path: "main.go", To: "docs/main.go", Status: api.FileMoved},
			{Path: "logo.png", Status: api.FileApart, Reason: "another file system"},
		}}, ""
	})
	f.ctrlClick("main.go")
	f.ctrlClick("logo.png")
	f.click("Move")
	f.open("docs/")
	f.click("Move here")
	f.see("main.go moved to docs")
	f.rightClick("notes.txt")
	f.click("Undo")
	if len(j.asked) != 1 {
		t.Errorf("asked %+v", j.asked)
	}
}
