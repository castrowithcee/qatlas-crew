package ui

import (
	"path"
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// A tab of the Files window can show a file, or a diff of a comparison, beside the folder it was opened from.

// folder is that of a tab of the window, for a file the one it lies in.
func (a *areaTab) folder() api.FilesAt {
	if a.Kind == state.KindFiles {
		return a.Area.(FolderShower).Folder()
	}
	at := api.FilesAt{Root: a.Dir, Path: path.Dir(a.Path)}
	if at.Path == "." {
		at.Path = ""
	}
	return at
}

// shownFolder is the whole path of the folder that a tab of the window shows, "" if it shows none.
func (a *areaTab) shownFolder() string {
	if a.Kind != state.KindFiles {
		return ""
	}
	return folderOf(a.folder())
}

// filesFileName is the name of the file of a tab, with what tells it from others of the machine with the same name.
func (m *Model) filesFileName(a *areaTab) string {
	own, all := &state.Tab{Kind: a.Kind, Dir: a.Dir, Path: a.Path}, &state.Space{}
	for i, b := range m.files.all() {
		if b != a && b.Kind == state.KindFile && b.files.home == a.files.home {
			all.Tabs = append(all.Tabs, &state.Tab{ID: state.ID(strconv.Itoa(i)), Kind: b.Kind, Dir: b.Dir, Path: b.Path})
		}
	}
	name, where := fileTabName(all, own)
	return name + where
}

// filesFolderTab is the tab of the same pane with the folder that goes with a: a itself, the one it was opened from, or
// the nearest one of its machine, before it if there is one. It is -1 for none.
func (m *Model) filesFolderTab(a *areaTab) int {
	pane, at := m.files.find(a)
	if pane < 0 {
		return -1
	}
	tabs := m.files.panes[pane].tabs
	if a.Kind == state.KindFiles {
		return at
	}
	if i := slices.Index(tabs, a.files.from); i >= 0 {
		return i
	}
	fits := func(b *areaTab) bool { return b.Kind == state.KindFiles && b.files.home == a.files.home }
	for i := at - 1; i >= 0; i-- {
		if fits(tabs[i]) {
			return i
		}
	}
	return slices.IndexFunc(tabs, fits)
}

// backToFolder goes from the file in front to its folder. The file stays open.
func (m *Model) backToFolder() {
	a := m.files.front()
	switch i := m.filesFolderTab(a); {
	case a.Kind == state.KindFiles:
	case i >= 0:
		m.selectFilesTab(i)
	default:
		m.anotherFilesTab()
	}
}
