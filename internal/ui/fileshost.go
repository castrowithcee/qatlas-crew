package ui

import (
	"path"
	"slices"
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

// OpenFile implements Host. A file that is open in the window already keeps its tab.
func (h filesHost) OpenFile(at api.FilesAt, spot FileSpot) {
	shows := state.Content{Kind: state.KindFile, Dir: at.Root, Path: at.Path}
	a := h.beside(shows, func(b *areaTab) bool { return b.File() == shows.File() })
	if a == nil {
		return
	}
	if f, ok := a.Area.(FileShower); ok {
		f.ShowFile(spot)
	}
	a.told = false // so that AreaShown comes again
	h.m.showFilesTab(a)
}

// ShowDiff implements Host. The window has one tab for diffs of each machine.
func (h filesHost) ShowDiff(what any, _ bool) {
	a := h.beside(state.Content{Kind: state.KindDiff, Dir: folderOf(h.of.folder())}, func(b *areaTab) bool { return b.Kind == state.KindDiff })
	if a != nil {
		h.m.giveDiff(a, what)
		h.m.showFilesTab(a)
	}
}

// beside is the tab of the machine of the area that is as wanted, in either pane, or a new one in the pane of the area for
// what shows names, nil for none.
func (h filesHost) beside(shows state.Content, wanted func(*areaTab) bool) *areaTab {
	if h.gone() {
		return nil
	}
	of := func(b *areaTab) bool { return b.files.home == h.of.files.home && wanted(b) }
	pane, _ := h.m.files.find(h.of)
	h.m.focusFilesPane(pane)
	var a *areaTab
	if i := slices.IndexFunc(h.m.files.all(), of); i >= 0 {
		a = h.m.files.all()[i]
	} else if i := slices.IndexFunc(h.m.files.left, of); i >= 0 {
		a = h.m.files.left[i]
		h.m.reopenFilesTab(a) // with the work that is left
	} else if a = h.m.insertFilesArea(h.of.files.home.id, shows); a == nil {
		return nil
	}
	a.files.from = h.of
	return a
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
		h.m.openClone(h.view().ID, folderOf(h.of.folder()))
	}
}

// FocusPane implements Host.
func (h filesHost) FocusPane(state.ID) {}
