package files

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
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
