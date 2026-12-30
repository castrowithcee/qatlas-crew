//go:build unix

package server

import (
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// Sudo changes nothing in an archive either, also one that only root may replace.
func TestArchiveRefusesSudo(t *testing.T) {
	h := newActionHost(t, 0)
	h.mode(t, filepath.Join(h.dir, "locked"), 0o755)
	zipped(t, filepath.Join(h.dir, "locked", "a.zip"), map[string]string{"f": "text", "d/g": "g"})
	h.mode(t, filepath.Join(h.dir, "locked"), 0o555)
	c, before := h.attachUndo(), h.tree(t)
	c.openSudo(api.SudoConnection)
	at := api.FilesAt{Root: h.dir}
	inside, folder := []string{"locked/a.zip/f"}, "locked/a.zip"
	for method, params := range map[string]any{
		api.MethodFilesWrite:      api.FilesWrite{FilesAt: below(at, "locked/a.zip/f"), Text: "new", Sudo: true},
		api.MethodFilesCreate:     api.FilesCreate{FilesAt: below(at, "locked/a.zip/new"), Sudo: true},
		api.MethodFilesRename:     api.FilesRename{FilesAt: below(at, "locked/a.zip/f"), Name: "h", Sudo: true},
		api.MethodFilesRemove:     api.FilesRemove{FilesAt: below(at, "locked/a.zip/d"), All: true, Sudo: true},
		api.MethodFilesMove:       api.FilesMove{FilesAt: at, Paths: []string{"own/mine"}, Into: folder, Sudo: true},
		api.MethodFilesRemoveMany: api.FilesRemoveMany{FilesAt: at, Paths: inside, Sudo: true},
		api.MethodFilesTrash:      api.FilesTrash{FilesAt: at, Paths: inside, Sudo: true},
		api.MethodFilesRenameMany: api.FilesRenameMany{FilesAt: at, Sudo: true,
			Entries: []api.EntryName{{Path: inside[0], Name: "h"}}},
		api.MethodFilesCopy:           api.FilesCopy{FilesAt: below(at, folder), From: at, Paths: []string{"own/mine"}, Sudo: true},
		api.MethodFilesPermissionsSet: api.FilesPermissionsSet{FilesAt: at, Paths: inside, Sudo: true},
	} {
		c.wantCode(api.CodeArchiveReadOnly, method, params)
	}
	if after := h.tree(t); after != before {
		t.Errorf("there is\n%s", after)
	}
}
