//go:build unix

package scenario

import (
	"io/fs"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// rootAction is one action on what only root may change.
type rootAction struct {
	name, method string
	params       func(c *rootClient, sudo bool) any
	want         func(tree map[string]string) // what it changes on the disk, nil for nothing
	check        func(t *testing.T, got answered)
	undo         bool
}

// rootActions are on the files of rootSeed.
func rootActions(h *rootHost) []rootAction {
	out := readActions(h)
	out = append(out, writeActions(h)...)
	out = append(out, moveActions(h)...)
	out = append(out, deleteActions(h)...)
	return append(out, rightsAction(h))
}

func readActions(h *rootHost) []rootAction {
	return []rootAction{
		{name: "list", method: api.MethodFilesList, params: func(_ *rootClient, sudo bool) any {
			return api.FilesList{FilesAt: h.at("secret"), Sudo: sudo}
		}, check: func(t *testing.T, got answered) {
			if !got.Sudo || len(got.Entries) != 1 || got.Entries[0].Name != "s" {
				t.Errorf("list: %s", got.raw)
			}
		}},
		{name: "read", method: api.MethodFilesRead, params: func(_ *rootClient, sudo bool) any {
			return api.FilesRead{FilesAt: h.at("secret/s"), Sudo: sudo}
		}, check: func(t *testing.T, got answered) {
			if !got.Sudo || got.Text != "s\n" {
				t.Errorf("read: %s", got.raw)
			}
		}},
	}
}

func writeActions(h *rootHost) []rootAction {
	return []rootAction{
		{name: "create a file", method: api.MethodFilesCreate, undo: true, params: func(_ *rootClient, sudo bool) any {
			return api.FilesCreate{FilesAt: h.at("data/new"), Sudo: sudo}
		}, want: func(tree map[string]string) { tree["data/new"] = entry(0o644, 0, 0, "") }},
		{name: "create a folder", method: api.MethodFilesCreate, undo: true, params: func(_ *rootClient, sudo bool) any {
			return api.FilesCreate{FilesAt: h.at("secret/dir"), Folder: true, Sudo: sudo}
		}, want: func(tree map[string]string) { tree["secret/dir"] = entry(fs.ModeDir|0o755, 0, 0, "") }},
		{name: "save", method: api.MethodFilesWrite, params: func(c *rootClient, sudo bool) any {
			// The group of the user may read the file, so the revision needs no sudo.
			var read api.FileContent
			c.must(api.MethodFilesRead, api.FilesRead{FilesAt: h.at("data/app.conf")}, &read)
			return api.FilesWrite{FilesAt: h.at("data/app.conf"), Text: "setting = new\n", Revision: read.Revision,
				Encoding: "utf-8", EOL: api.EOLLF, Sudo: sudo}
		}, want: func(tree map[string]string) { tree["data/app.conf"] = entry(0o640, 0, h.gid, "setting = new\n") },
			check: func(t *testing.T, got answered) {
				if got.Status != api.FileSaved {
					t.Errorf("save: %s", got.raw)
				}
			}},
		{name: "rename", method: api.MethodFilesRename, undo: true, params: func(_ *rootClient, sudo bool) any {
			return api.FilesRename{FilesAt: h.at("data/a"), Name: "z", Sudo: sudo}
		}, want: func(tree map[string]string) { moveTree(tree, "data/a", "data/z") }},
		{name: "rename several", method: api.MethodFilesRenameMany, undo: true, params: func(_ *rootClient, sudo bool) any {
			return api.FilesRenameMany{FilesAt: h.at(""), Sudo: sudo,
				Entries: []api.EntryName{{Path: "data/a", Name: "b"}, {Path: "data/b", Name: "a"}}}
		}, want: func(tree map[string]string) { tree["data/a"], tree["data/b"] = tree["data/b"], tree["data/a"] }},
	}
}

func moveActions(h *rootHost) []rootAction {
	move := func(name, into string, paths ...string) rootAction {
		return rootAction{name: name, method: api.MethodFilesMove, undo: true, params: func(_ *rootClient, sudo bool) any {
			return api.FilesMove{FilesAt: h.at(""), Paths: paths, Into: into, Sudo: sudo}
		}}
	}
	out := []rootAction{move("move", "dest", "data/a", "data/sub"), move("move out of a closed folder", "data", "secret/s")}
	out[0].want = func(tree map[string]string) {
		moveTree(tree, "data/a", "dest/a")
		moveTree(tree, "data/sub", "dest/sub")
	}
	out[1].want = func(tree map[string]string) { moveTree(tree, "secret/s", "data/s") }
	copies := func(name string, move bool, paths ...string) rootAction {
		return rootAction{name: name, method: api.MethodFilesCopy, undo: true, params: func(_ *rootClient, sudo bool) any {
			return api.FilesCopy{FilesAt: h.at("dest"), From: h.at(""), Paths: paths, Move: move, Sudo: sudo}
		}}
	}
	// A copy keeps the owner, the group and the permissions.
	copied := copies("copy", false, "data/app.conf", "data/sub", "secret/s")
	copied.want = func(tree map[string]string) {
		tree["dest/app.conf"], tree["dest/s"] = tree["data/app.conf"], tree["secret/s"]
		tree["dest/sub"], tree["dest/sub/c"] = tree["data/sub"], tree["data/sub/c"]
	}
	moved := copies("move with the job of copies", true, "data/sub")
	moved.want = func(tree map[string]string) { moveTree(tree, "data/sub", "dest/sub") }
	return append(out, copied, moved)
}

func deleteActions(h *rootHost) []rootAction {
	without := func(names ...string) func(map[string]string) {
		return func(tree map[string]string) {
			for _, name := range names {
				delete(tree, name)
			}
		}
	}
	return []rootAction{
		{name: "trash", method: api.MethodFilesTrash, undo: true, params: func(_ *rootClient, sudo bool) any {
			return api.FilesTrash{FilesAt: h.at(""), Paths: []string{"data/a", "secret/s", "data/sub"}, Sudo: sudo}
		}, want: without("data/a", "secret/s", "data/sub", "data/sub/c")},
		{name: "delete for good", method: api.MethodFilesRemove, params: func(_ *rootClient, sudo bool) any {
			return api.FilesRemove{FilesAt: h.at("data/sub"), All: true, Sudo: sudo}
		}, want: without("data/sub", "data/sub/c")},
		{name: "delete several for good", method: api.MethodFilesRemoveMany, params: func(_ *rootClient, sudo bool) any {
			return api.FilesRemoveMany{FilesAt: h.at(""), Paths: []string{"data/sub", "secret/s"}, All: true, Sudo: sudo}
		}, want: without("data/sub", "data/sub/c", "secret/s")},
	}
}

// rightsAction changes owner, group and permissions of files and folders with all they hold.
func rightsAction(h *rootHost) rootAction {
	return rootAction{name: "permissions and owner", method: api.MethodFilesPermissionsSet,
		params: func(_ *rootClient, sudo bool) any {
			return api.FilesPermissionsSet{FilesAt: h.at(""), Paths: []string{"data/a", "data/sub", "secret"}, Inside: true,
				Owner: h.name, Group: h.group, Files: &api.ModeChange{Set: 0o060, Clear: 0o004},
				Folders: &api.ModeChange{Set: 0o070, Clear: 0o005}, Sudo: sudo}
		}, want: func(tree map[string]string) {
			tree["data/a"] = entry(0o660, h.uid, h.gid, "a\n")
			tree["data/sub"] = entry(fs.ModeDir|0o770, h.uid, h.gid, "")
			tree["data/sub/c"] = entry(0o660, h.uid, h.gid, "c\n")
			tree["secret"] = entry(fs.ModeDir|0o770, h.uid, h.gid, "")
			tree["secret/s"] = entry(0o660, h.uid, h.gid, "s\n")
		}}
}
