package ui

import (
	"cmp"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// unsavedSign is before the name of a file with changes that are not saved.
const unsavedSign = "● "

// FileSpot is where a file opens.
type FileSpot struct {
	Edit  bool   // in the editor
	Line  int    // 0 for where it is
	Query string // to mark in the text
}

// FileShower is the area of a file.
type FileShower interface {
	Area
	// ShowFile takes that the user opened the file, also when its tab was there before. AreaShown follows.
	ShowFile(FileSpot)
	// Editing reports that the editor is open.
	Editing() bool
}

func (h areaHost) OpenFile(at api.FilesAt, spot FileSpot) {
	h.open(api.TabOpen{Kind: state.KindFile, Dir: at.Root, Path: at.Path}, func(a Area) {
		if f, ok := a.(FileShower); ok {
			f.ShowFile(spot)
		}
	})
}

func (h areaHost) EditedElsewhere() bool {
	if h.gone() {
		return false
	}
	for _, a := range h.m.areas.tabs {
		if f, ok := a.Area.(FileShower); ok && a != h.of && a.File() == h.of.File() && f.Editing() {
			h.m.selectTab(a.tab)
			h.m.hintSay("This file is being edited in this tab")
			return true
		}
	}
	return false
}

// backToFiles reports that the way back leads to the list of files: in the narrow view a file fills the screen, and
// there is no tab row.
func (m *Model) backToFiles() bool {
	_, tab := m.client.Tab()
	return m.narrow() && tab != nil && tab.Kind == state.KindFile
}

// leaveTab leaves a tab without a terminal.
func (m *Model) leaveTab() {
	if m.backToFiles() {
		m.openArea(state.KindFiles)
		return
	}
	m.toTerminal()
}

// name is what the area is called where its tab may be gone.
func (a *areaTab) name() string {
	if a.Kind == state.KindFile {
		return clean(baseOf(a.Path), false)
	}
	return kindTitle(a.Kind)
}

func baseOf(path string) string { return path[strings.LastIndexByte(path, '/')+1:] }

func fileName(t *state.Tab) string { return baseOf(t.Path) }

// fileTabName is the name of the file of a tab, and what tells it from tabs with files of the same name: the end of its
// folder, and the worktree.
func fileTabName(sp *state.Space, t *state.Tab) (name, where string) {
	folders := func(t *state.Tab) []string {
		parts := strings.FieldsFunc(t.Content().File(), func(r rune) bool { return r == '/' || r == '\\' })
		return parts[:max(len(parts)-1, 0)]
	}
	own, need, apart := folders(t), 0, false
	for _, other := range sp.Tabs {
		switch {
		case other.ID == t.ID || other.Kind != state.KindFile || fileName(other) != fileName(t):
		case other.Group != t.Group:
			apart = true
		default:
			theirs := folders(other)
			same := 0
			for same < min(len(own), len(theirs)) && own[len(own)-1-same] == theirs[len(theirs)-1-same] {
				same++
			}
			need = max(need, same+1)
		}
	}
	if need > 0 {
		where = " · " + clean(cmp.Or(strings.Join(own[max(len(own)-need, 0):], "/"), "/"), false)
	}
	if g := groupOf(sp, t); apart && g != nil {
		where += " · " + clean(g.Name, false)
	}
	return clean(fileName(t), false), where
}
