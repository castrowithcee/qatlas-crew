package files

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// packed is a disk with an archive "back.tar.gz", as a server with the capability lists it.
func packed() *disk {
	d := newDisk()
	arc := file("back.tar.gz")
	arc.Archive, arc.Size = true, 2048
	d.folders[key(d.root, "")] = []api.FileEntry{dir("docs"), arc, file("same.txt")}
	d.folders[key(d.root, "docs")] = []api.FileEntry{file("a.md")}
	d.folders[key(d.root, "back.tar.gz")] = []api.FileEntry{dir("conf"), file("dump.sql")}
	d.folders[key(d.root, "back.tar.gz/conf")] = []api.FileEntry{file("app.env")}
	d.files[key(d.root, "back.tar.gz/dump.sql")] = api.FileContent{Status: api.FileText, Text: "dump\n", Size: 5, ReadOnly: true}
	return d
}

func TestAnArchiveOpensLikeAFolder(t *testing.T) {
	f := opened(t, 100, 30, packed())
	f.lists("..", "▸ back.tar.gz  2.0 KiB", "▸ docs/", "same.txt")
	f.goAt("back.tar.gz")
	f.press(right)
	f.settle()
	screen := strings.Join(f.screen(), "\n")
	for _, want := range []string{"▾ ", "back.tar.gz  read only", "dump.sql", "conf/"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("no %q\n%s", want, screen)
		}
	}
	f.press(left)
	f.settle()
	f.lists("..", "▸ back.tar.gz  2.0 KiB", "▸ docs/", "same.txt")
}

func TestNothingIsChangedInAnArchive(t *testing.T) {
	f := opened(t, 100, 30, packed())
	f.lists("..", "▸ back.tar.gz  2.0 KiB", "▸ docs/", "same.txt")
	f.goAt("back.tar.gz/dump.sql")
	for _, key := range []string{"f2", "delete", "n", "N", "e", "ctrl+x", "ctrl+v"} {
		f.area.at.note = ""
		f.send(look.Press(key))
		f.settle()
		if f.area.at.note != archiveNote {
			t.Errorf("%s: note %q", key, f.area.at.note)
		}
	}
	f.isAt("back.tar.gz/dump.sql")
	labels := map[string]bool{}
	for _, c := range f.area.choices(f.area.at.about()) {
		labels[c.Label] = true
	}
	for _, no := range []string{"Edit", "Rename", "Delete", "Move", "New file", "Pack", "Paste here", "Disk usage", "Blame"} {
		if labels[no] {
			t.Errorf("the menu has %q", no)
		}
	}
	if !labels["Copy"] || !labels["Copy path"] {
		t.Errorf("menu %v", labels)
	}
}

func TestTheArchiveItselfStaysAFile(t *testing.T) {
	f := opened(t, 100, 30, packed())
	f.lists("..", "▸ back.tar.gz  2.0 KiB", "▸ docs/", "same.txt")
	f.goAt("back.tar.gz")
	labels := func() map[string]bool {
		out := map[string]bool{}
		for _, c := range f.area.choices(f.area.at.about()) {
			out[c.Label] = true
		}
		return out
	}()
	for _, want := range []string{"Rename", "Delete", "Unpack", "Move", "New file"} {
		if !labels[want] {
			t.Errorf("the menu lacks %q: %v", want, labels)
		}
	}
	f.press(right)
	f.area.at.note = ""
	f.send(look.Press("n"))
	f.settle()
	if f.area.at.note != archiveNote {
		t.Errorf("new in an open archive: note %q", f.area.at.note)
	}
	f.press(left)
	f.send(look.Press("n"))
	f.settle()
	f.see("New file") // closed, it is a file like any other
}

func TestASelectionWithArchiveEntriesIsNeverChanged(t *testing.T) {
	f := opened(t, 100, 30, packed())
	f.lists("..", "▸ back.tar.gz  2.0 KiB", "▸ docs/", "same.txt")
	f.pickAt("back.tar.gz/dump.sql", "same.txt")
	f.server.Requests()
	for _, key := range []string{"delete", "f2", "ctrl+x"} {
		f.area.at.note = ""
		f.send(look.Press(key))
		f.settle()
		if f.area.at.note != archiveNote {
			t.Errorf("%s: note %q", key, f.area.at.note)
		}
	}
	for _, c := range f.area.selectionChoices(f.area.at) {
		if c.Label == "Delete" || c.Label == "Move" || c.Label == "Pack" || c.Label == "Rename" {
			t.Errorf("the menu has %q", c.Label)
		}
	}
	for _, r := range f.requests() {
		if strings.HasPrefix(r, "files.trash") || strings.HasPrefix(r, "files.move") || strings.HasPrefix(r, "files.remove") {
			t.Errorf("asked %s", r)
		}
	}
}

func TestAFileInAnArchiveIsOnlyRead(t *testing.T) {
	f := opened(t, 100, 30, packed())
	f.lists("..", "▸ back.tar.gz  2.0 KiB", "▸ docs/", "same.txt")
	f.goAt("back.tar.gz/dump.sql")
	f.press(enter)
	f.see("Read only: the file is in an archive.", "dump")
	f.gone("Edit", "Blame", "Insert path")
	f.press(tea.Key{Code: 'e', Text: "e"})
	f.see(archiveNote)
	if f.editor() != nil {
		t.Error("an editor opened")
	}
}

func TestCopyingOutOfAnArchive(t *testing.T) {
	f := opened(t, 100, 30, packed())
	f.lists("..", "▸ back.tar.gz  2.0 KiB", "▸ docs/", "same.txt")
	f.goAt("back.tar.gz/dump.sql")
	f.press(ctrl('c'))
	if !strings.HasSuffix(f.clip, "back.tar.gz/dump.sql") {
		t.Errorf("the clipboard has %q", f.clip)
	}
	f.goAt("docs")
	disk := clienttest.NewFiles("/work/demo", map[string]string{"/work/demo/back.tar.gz/dump.sql": "dump"})
	disk.Serve(f.server)
	f.side.Host = "example.com"
	f.side.Extra = func(context.Context) (*proto.Conn, error) {
		s, conn := clienttest.Start(t, nil)
		disk.Serve(s)
		return conn, nil
	}
	f.press(ctrl('v'))
	testutil.WaitFor(t, deadline, "the copy", func() bool {
		f.model.Update(ui.Wake())
		f.model.Update(ui.TransferWake())
		return disk.Has("/work/demo/docs/dump.sql") == "dump"
	})
}

func TestAnArchiveThatChangesIsReadAgain(t *testing.T) {
	d := packed()
	f := opened(t, 100, 30, d)
	f.lists("..", "▸ back.tar.gz  2.0 KiB", "▸ docs/", "same.txt")
	f.goAt("back.tar.gz")
	f.press(right)
	d.set(func() {
		d.folders[key(d.root, "back.tar.gz")] = []api.FileEntry{file("new.sql")}
	})
	f.refresh()
	f.lists("..", "▾ back.tar.gz  read only", "new.sql", "▸ docs/", "same.txt")
}

func TestAnArchiveOfAnOlderServerIsAFile(t *testing.T) {
	d := packed()
	d.folders[key(d.root, "")] = []api.FileEntry{file("back.tar.gz")}
	f := opened(t, 100, 30, d, proto.CapFilesArchive)
	f.lists("..", "back.tar.gz")
}

func TestScreenOfAnOpenArchive(t *testing.T) {
	for name, width := range map[string]int{"archive": 100, "archive_narrow": 48} {
		f := opened(t, width, 24, packed())
		f.area.expose(f.area.at, "back.tar.gz/conf")
		f.send(ui.Wake())
		f.settle()
		f.area.at.markRow(f.area.at.rowOf("back.tar.gz"))
		f.press(right)
		f.snapshot(name)
	}
}

func TestAnArchiveThatCannotBeReadSaysWhy(t *testing.T) {
	d := packed()
	delete(d.folders, key(d.root, "back.tar.gz"))
	f := opened(t, 100, 30, d)
	f.goAt("back.tar.gz")
	f.server.Answer(api.MethodFilesList, func(raw json.RawMessage) (any, string) {
		if decode[api.FilesList](raw).Path == "back.tar.gz" {
			return nil, api.CodeArchiveEncrypted
		}
		return d.list(raw)
	})
	f.press(right)
	f.see("Could not read this folder: refused") // with the words of the server, here those of the imitated one
}
