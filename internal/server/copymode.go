package server

import (
	"slices"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// maxSearch is the longest text a search takes.
const maxSearch = 256

func init() { methods[api.MethodPaneCopyMode] = handle((*client).copyMode) }

// copyMotion reads a name of api.CopyMotions, which are in the order of the constants of vt.
func copyMotion(name string) (vt.Motion, bool) {
	i := slices.Index(api.CopyMotions, name)
	return vt.MoveLeft + vt.Motion(i), i >= 0
}

func (c *client) copyMode(p api.PaneCopy) (any, error) {
	if utf8.RuneCountInString(p.Text) > maxSearch {
		return nil, invalid("search text too long")
	}
	if p.Do == api.CopyFind {
		return c.copyFind(p)
	}
	motion, moves := copyMotion(p.Do)
	var out api.CopyResult
	err := c.onEmulator(p.Pane, func(emu *vt.Emulator) error {
		switch {
		case moves:
			emu.CopyMove(motion)
		case p.Do == api.CopyStart:
			emu.CopyStart()
		case p.Do == api.CopyStop:
			emu.CopyStop()
		case p.Do == api.CopySelect:
			emu.CopySelect(vt.SelectChars)
		case p.Do == api.CopySelectLines:
			emu.CopySelect(vt.SelectLines)
		case p.Do == api.CopyUnselect:
			emu.ClearSelection()
		case p.Do == api.CopyYank:
			out.Text, _ = emu.SelectedText()
			emu.CopyStop()
		default:
			return invalid("copy step %q", truncate(p.Do, 32))
		}
		return nil
	})
	if err == nil {
		c.noteCopying(p)
	}
	return out, err
}

// copyFind searches beside the other requests: a long history takes a while,
// and input must not wait for it. An empty text ends the search.
func (c *client) copyFind(p api.PaneCopy) (any, error) {
	var run func() (vt.Hit, bool)
	err := c.onEmulator(p.Pane, func(emu *vt.Emulator) error {
		if p.Text == "" {
			emu.ClearCopySearch()
		} else {
			run = emu.PrepareCopySearch(p.Text, p.Backward)
		}
		return nil
	})
	if err != nil || run == nil {
		return api.CopyResult{}, err
	}
	return deferred(func() (any, error) {
		hit, found := run()
		// The screen shows where the search went. The pane may be gone.
		_ = c.onEmulator(p.Pane, func(*vt.Emulator) error { return nil })
		return api.CopyResult{Found: found, Index: hit.Index, Total: hit.Total, More: hit.More}, nil
	}), nil
}

// noteCopying remembers the pane whose copy mode ends with the connection.
func (c *client) noteCopying(p api.PaneCopy) {
	switch p.Do {
	case api.CopyStart:
		c.copying = p.Pane
	case api.CopyStop, api.CopyYank:
		c.copying = ""
	}
}

// endCopying leaves the copy mode a client left behind.
func (c *client) endCopying() {
	if c.copying == "" {
		return
	}
	id := c.copying
	c.copying = state.ID("")
	_ = c.onEmulator(id, func(emu *vt.Emulator) error {
		emu.CopyStop()
		return nil
	})
}

// copyCursor puts the cursor of copy mode where the screen shows that of the
// program.
func copyCursor(emu *vt.Emulator, s *vt.Screen) {
	at, ok := emu.CopyCursor()
	if !ok {
		return
	}
	scroll := emu.ScrollInfo()
	y := at.Row - (scroll.MaxOffset - scroll.OffsetFromBottom)
	s.Cursor = vt.Cursor{X: at.Col, Y: y, Visible: true, InView: true, Shape: vt.CursorBlock}
}
