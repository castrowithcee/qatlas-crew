package ui

import (
	"path"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/preview"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// view is the machine the area is about, with its connection: the one that shows, or that of a tab of the Files window.
// It is nil for such a tab that is gone.
func (h areaHost) view() *machineView {
	if h.of.files != nil {
		v, _ := h.m.filesView(h.of)
		return v
	}
	return &machineView{h.m.machine.now, h.m.client.Client}
}

// asks is what sends the requests of the frame for the area.
func (h areaHost) asks() caller {
	if h.of.files != nil {
		return h.of.files.client
	}
	return h.m.client
}

// filesHost is the host of a tab of the Files window. It leaves out all that would need a space, a terminal or a tab
// beside one.
type filesHost struct{ areaHost }

// PathChoices implements Host.
func (h filesHost) PathChoices(at api.FilesAt) []Choice {
	run := func(m *Model) {
		if v := h.view(); v != nil {
			m.withPathOn(v.c, api.PathAt{FilesAt: at}, func(m *Model, path string) { m.copyPath(v.Machine, path) })
		}
	}
	return []Choice{{Label: "Copy path", Msg: frameChoice(run)}}
}

// OpenFile implements Host.
func (h filesHost) OpenFile(api.FilesAt, FileSpot) {
	h.m.hintSay("So far a file opens only in the view Files of a space")
}

// ShowDiff implements Host.
func (h filesHost) ShowDiff(any, bool) {
	h.m.hintSay("So far a diff opens only in the view Files of a space")
}

// Preview implements Host. The page gets the folder of the file alone, which must not be a whole disk.
func (h filesHost) Preview(at api.FilesAt, safe bool) {
	folder := at
	if folder.Path = path.Dir(at.Path); folder.Path == "." {
		folder.Path = ""
	}
	if topOfDisk(folderOf(folder)) {
		h.m.informOver(nil, noPreview, "This file lies at the top of the disk, so its page could read the whole disk. "+
			"Copy it into a folder of its own first.")
		return
	}
	if !h.gone() {
		h.m.startPreview(h.view().ID, at, preview.Order{Safe: safe, Alone: true})
	}
}

// topOfDisk reports a folder with a whole disk in it, of any system.
func topOfDisk(folder string) bool {
	rest := strings.TrimRight(folder, `/\`)
	return rest == "" || len(rest) == 2 && rest[1] == ':'
}

// ToTerminal implements Host.
func (h filesHost) ToTerminal() {}

// EditedElsewhere implements Host.
func (h filesHost) EditedElsewhere() bool { return false }

// OpenRepo implements Host.
func (h filesHost) OpenRepo(string) {}

// OpenFiles implements Host.
func (h filesHost) OpenFiles([]string) {}

// ShowCommit implements Host.
func (h filesHost) ShowCommit(CommitShown) {}

// OpenSpace implements Host.
func (h filesHost) OpenSpace(string) {}

// CloneRepository implements Host.
func (h filesHost) CloneRepository() {
	if !h.gone() {
		h.m.openClone(h.view().ID, folderOf(h.of.Area.(FolderShower).Folder()))
	}
}

// FocusPane implements Host.
func (h filesHost) FocusPane(state.ID) {}
