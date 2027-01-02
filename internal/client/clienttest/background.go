package clienttest

import (
	"errors"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// capabilities are those of both ends, apart from the ones the server lacks.
func capabilities(lacks []string) []string {
	all := []string{proto.CapScreenDelta, proto.CapPixelMouse, proto.CapScreenImages, proto.CapAllKeys,
		proto.CapScreenLinks, proto.CapScreenMatches, proto.CapCursorDefault, proto.CapNotify, proto.CapBackground,
		proto.CapFilesSudo,
		proto.CapFilesArchive,
		proto.CapFilesText,
		proto.CapFilesPermissions,
		proto.CapFilesSecurity,
		proto.CapFilesCopy,
		proto.CapPasteGuard, proto.CapPasteAtPrompt, proto.CapPasteImage, proto.CapHandover, proto.CapTransfer, proto.CapFileSums, proto.CapFilesReadable,
		proto.CapPaneInset, proto.CapPaneInsetRows, proto.CapScripts, proto.CapTabKinds, proto.CapTabMirrors, proto.CapTabDiffs,
		proto.CapFilesUndo, proto.CapFilesTrash, proto.CapFilesUsage, proto.CapFilesSearches, proto.CapFilesRenameMany,
		proto.CapFilesSearch,
		proto.CapGitBlame,
		proto.CapGitClone,
		proto.CapGitClones,
		proto.CapGitCompare,
		proto.CapLargeFiles,
		proto.CapLargeLimits,
		proto.CapLargeTell,
		proto.CapPanePaths}
	return slices.DeleteFunc(all, func(c string) bool { return slices.Contains(lacks, c) })
}

// attach is called with mu held.
func (s *Server) attach(p params) error {
	s.attached = true
	return errors.Join(s.session.Join(me, p.Cols, p.Rows), s.session.SetOneTab(me, p.OneTab), s.place(p.Background == true))
}

// place is called with mu held.
func (s *Server) place(background bool) error {
	s.background = background
	if background {
		return s.session.Behind(me)
	}
	return errors.Join(s.session.Front(me), s.session.Touch(me))
}

// Told sends that the server has told the agent of a pane about large files.
func (s *Server) Told(space, pane state.ID, told api.LargeTold) {
	s.aside(api.EventLargeTold, api.Event{Space: space, Pane: pane, Told: &told})
}
