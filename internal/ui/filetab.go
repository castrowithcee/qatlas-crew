package ui

import (
	"cmp"
	"slices"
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
	Blame bool   // with the commit of each line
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
	if h.gone() {
		return
	}
	p := api.TabOpen{Kind: state.KindFile, Space: h.of.space, Group: h.of.group, Dir: at.Root, Path: at.Path}
	h.m.openFile(p, h.from(), spot)
}

// openFile opens a file in a tab. from is the tab with the folder it is opened for, see areaTab.
func (m *Model) openFile(p api.TabOpen, from state.ID, spot FileSpot) {
	m.openTab(p, func(a *areaTab) {
		a.from = from
		if f, ok := a.Area.(FileShower); ok {
			f.ShowFile(spot)
		}
		a.told = false // so that AreaShown comes again
	})
}

// from is the tab with the folder of the area if that is not the one of its space or worktree, else "".
func (h areaHost) from() state.ID {
	if h.of.docked() {
		if h.of.Away {
			return h.of.asks
		}
		return ""
	}
	if sp, t := tabIn(h.m.client.Client, h.of.tab); t != nil {
		if o := h.m.otherTab(sp, t); o != nil {
			return o.ID
		}
	}
	return ""
}

func (h areaHost) EditedElsewhere() bool {
	if h.gone() {
		return false
	}
	for _, a := range slices.Concat(h.m.areas.tabs, h.m.files.tabs) {
		f, ok := a.Area.(FileShower)
		if ok && a != h.of && a.File() == h.of.File() && h.m.areaHome(a) == h.m.areaHome(h.of) && f.Editing() {
			h.m.goToEdited(a)
			return true
		}
	}
	return false
}

// areaHome is the machine of an area that reaches the frame.
func (m *Model) areaHome(a *areaTab) home {
	if a.files != nil {
		return a.files.home
	}
	return homeOf(m.machine.now)
}

// goToEdited shows the tab where a file is being edited, in the space or in the Files window.
func (m *Model) goToEdited(a *areaTab) {
	switch {
	case a.files == nil:
		m.closeFiles()
		m.selectTab(a.tab)
	default:
		if !m.files.open {
			m.openFiles()
		}
		m.selectFilesTab(slices.Index(m.files.tabs, a))
	}
	m.hintSay("This file is being edited in this tab")
}

// backToFiles reports that the way back leads to the list of files: in the narrow view a file fills the screen, and
// there is no tab row. In the Files window it does so for a diff too.
func (m *Model) backToFiles() bool {
	if a := m.files.front(); m.inFiles() {
		return m.narrow() && a != nil && a.Kind != state.KindFiles
	}
	_, tab := m.client.Tab()
	return m.narrow() && m.viewWithKeys() == "" && tab != nil && tab.Kind == state.KindFile
}

// leaveTab gives the keyboard back from the area that has it: from a view to the tab beside it, else to the terminal.
func (m *Model) leaveTab() {
	switch {
	case m.inFiles():
		m.backToFolder()
	case m.backToFiles():
		m.openArea(state.KindFiles)
	case m.viewWithKeys() != "" && !m.narrow():
		m.leaveView()
	default:
		m.toTerminal()
	}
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
