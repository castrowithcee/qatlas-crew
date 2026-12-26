package files

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// The server finds the folder on another file system, so the entries are copied there and then removed.
func TestMoveToAnotherFileSystem(t *testing.T) {
	f := amongMachines(t, "one")
	f.goTo("one")
	disk := f.disks["one"]
	disk.Add("/srv/a.txt", "a")
	disk.Add("/srv/b.txt", "b")
	disk.Add("/srv/mnt", clienttest.Folder)
	f.refresh()
	move := func(names ...string) {
		f.t.Helper()
		for _, name := range names {
			f.ctrlClick(name)
		}
		f.press(ctrl('x'))
		f.open("mnt/")
		f.press(tea.Key{Code: 'h', Text: "h"})
	}
	move("a.txt", "docs/")
	f.arrives("one", "/srv/mnt/a.txt", "a")
	f.arrives("one", "/srv/mnt/docs/old.txt", "old")
	f.until("the originals to go", func() bool { return disk.Has("/srv/a.txt")+disk.Has("/srv/docs") == "" })
	f.until("the list to show it", func() bool { return !f.shows("a.txt") && !f.shows("docs/") })

	disk.Refuse("/srv/b.txt", "it changed after it was copied")
	move("b.txt")
	f.arrives("one", "/srv/mnt/b.txt", "b")
	f.until("what went wrong", func() bool { return f.shows("Move incomplete") })
	if disk.Has("/srv/b.txt") != "b" {
		t.Error("the original is gone")
	}
}

// What is typed in an open file goes along, unless the user has begun to change the file at the new place too.
func TestOpenFilesFollowAMove(t *testing.T) {
	d := demo()
	f := opened(t, 90, 24, d)
	f.open("main.go")
	f.click("Edit")
	f.type_("x")
	b := f.area.at.edit
	arrive := func(from, to string) {
		f.t.Helper()
		f.send(ui.FilesArrived{Root: d.root, Moved: []transfer.Moved{{From: from, To: to}}})
		f.settle()
	}
	arrive("main.go", "docs/main.go")
	if b.path != "docs/main.go" || !b.dirty() || f.area.buffers[bufferKey(d.root, "docs/main.go")] != b {
		t.Errorf("the buffer is of %q", b.path)
	}
	arrive("notes.txt", "docs/main.go")
	if b.closed || !slices.Contains(f.area.under(d.root, "docs"), b) {
		t.Error("the changes are gone")
	}
}
