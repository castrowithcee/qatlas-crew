package ui

import (
	"path"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

const (
	comparingFiles = "Comparing files"
	notCompared    = "Not compared"
)

// CompareHost is what an area asks the frame for to compare.
type CompareHost interface {
	// Compare compares two entries of the machine, or asks for the other folder, or file if file says so, of any
	// machine to compare one with. The area then gets CompareStarted.
	Compare(at []api.FilesAt, file bool)
	// CompareOutdated says that the server of a machine cannot compare yet and offers the update.
	CompareOutdated(machine string)
}

// CompareStarted has an area compare two places, each a folder or a file of a machine.
type CompareStarted struct{ Left, Right transfer.Place }

// Closer is an area with something that goes on until it ends, such as a comparison. Close is called when the area
// ends, and what it returns is run.
type Closer interface{ Close() tea.Cmd }

// endArea ends what an area that goes away still does.
func (m *Model) endArea(a *areaTab) {
	if c, ok := a.Area.(Closer); ok {
		if cmd := c.Close(); cmd != nil {
			m.later = append(m.later, cmd)
		}
	}
}

// endAreas ends what all areas do, at once, as the user interface ends.
func (m *Model) endAreas() {
	all := slices.Concat(m.areas.tabs, m.areas.left, m.files.all(), m.files.left)
	for _, p := range m.areas.parked {
		all = append(all, p.views...)
	}
	for _, a := range all {
		if c, ok := a.Area.(Closer); ok {
			if cmd := c.Close(); cmd != nil {
				cmd()
			}
		}
	}
}

// Compare compares two entries of the machine of the area, or asks for the other folder or file for one, which file
// says it is.
func (h areaHost) Compare(at []api.FilesAt, file bool) {
	if h.gone() || len(at) == 0 {
		return
	}
	m := h.m
	left := transfer.Place{Machine: h.view().ID, At: at[0]}
	if len(at) > 1 {
		h.startCompare(left, transfer.Place{Machine: left.Machine, At: at[1]})
		return
	}
	s := &sending{at: at, start: folderOf(at[0])}
	if file {
		parent := at[0]
		if parent.Path = path.Dir(parent.Path); parent.Path == "." {
			parent.Path = ""
		}
		s.start, s.file = folderOf(parent), path.Base(at[0].Path)
	}
	s.with = func(_ *Model, machine string, right api.FilesAt) {
		h.startCompare(left, transfer.Place{Machine: machine, At: right})
	}
	m.picker = &picker{send: s}
	list := m.pickable()
	if len(list) == 0 {
		m.picker = nil
		m.hintSay("No machine is connected")
		return
	}
	other := slices.IndexFunc(list, func(v *machineView) bool { return v.ID != left.Machine })
	m.pickOn(list[max(other, 0)])
}

func (h areaHost) startCompare(left, right transfer.Place) {
	if h.gone() {
		return
	}
	m := h.m
	for _, p := range []*transfer.Place{&left, &right} {
		if !m.reachToCompare(p) {
			return
		}
	}
	m.deliver(h.of, CompareStarted{left, right})
	m.relayout()
}

// reachToCompare fills in the way to the machine of p, or says why there is none.
func (m *Model) reachToCompare(p *transfer.Place) bool {
	why := m.reach(p)
	v, known := m.viewOf(p.Machine)
	switch {
	case why == needsNewer(p.Name), why == "" && known && !(v.c.Can(proto.CapFileSums) && v.c.Can(proto.CapFilesReadable)):
		m.tellOutdated(p.Machine, comparingFiles)
	case why != "":
		m.informOver(m.pop, notCompared, strings.Replace(why, "copy files", "compare files", 1)+".")
	default:
		return true
	}
	return false
}

// CompareOutdated offers the update of a machine whose server cannot compare.
func (h areaHost) CompareOutdated(machine string) {
	if _, ok := h.m.viewOf(machine); ok || machine == machines.Own {
		h.m.tellOutdated(machine, comparingFiles)
	}
}

// FolderOf is the whole path of a folder or file, as its machine writes it.
func FolderOf(at api.FilesAt) string { return folderOf(at) }

// SizeText writes a number of bytes.
func SizeText(n int64) string { return sizeText(n) }
