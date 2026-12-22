package state

import (
	"fmt"
	"strconv"
	"strings"
)

// maxSavedCells bounds the size of a loaded tab, which validation allocates.
const maxSavedCells = 1 << 20

// Saved is what outlives a restart of the server: the persistent part of a
// session and what is needed to start the programs of its panes again.
type Saved struct {
	Session *Session         `json:"session"`
	Panes   map[ID]SavedPane `json:"panes,omitempty"`
}

// SavedPane is how the program of a pane is started again.
type SavedPane struct {
	Dir     string   `json:"dir,omitempty"`     // last reported
	Command []string `json:"command,omitempty"` // empty for the default shell
}

// Capture returns what of s is saved. It shares the spaces with s. Runtime
// data, the event number included, is left out, so that an unchanged session
// gives equal results.
func Capture(s *Session, panes map[ID]SavedPane) Saved {
	return Saved{Session: &Session{ID: s.ID, Spaces: s.Spaces, NextID: s.NextID}, Panes: panes}
}

// Check reports whether loaded data is a usable session. It is not trusted:
// every rule of the model must hold, and new IDs must not repeat saved ones.
func (v *Saved) Check() error {
	s := v.Session
	if s == nil {
		return fmt.Errorf("%w: no session", ErrInvalid)
	}
	if err := checkIDs(s, v.Panes); err != nil {
		return err
	}
	return s.Validate()
}

// checkIDs rules out what Validate cannot take: missing objects, huge tabs and
// IDs ahead of the counter.
func checkIDs(s *Session, panes map[ID]SavedPane) error {
	ids := []ID{s.ID}
	for _, sp := range s.Spaces {
		if sp == nil {
			return fmt.Errorf("%w: missing space", ErrInvalid)
		}
		ids = append(ids, sp.ID)
		for _, g := range sp.Groups {
			if g == nil {
				return fmt.Errorf("%w: missing group", ErrInvalid)
			}
			ids = append(ids, g.ID)
		}
		for _, t := range sp.Tabs {
			if t == nil || t.Cols > maxSavedCells || t.Rows > maxSavedCells ||
				int64(t.Cols)*int64(t.Rows) > maxSavedCells || checkNode(t.Root) != nil {
				return fmt.Errorf("%w: broken tab in space %q", ErrInvalid, sp.ID)
			}
			ids = append(append(ids, t.ID), t.PaneIDs()...)
		}
	}
	for id := range panes {
		ids = append(ids, id)
	}
	for _, id := range ids {
		_, number, _ := strings.Cut(string(id), "_")
		if n, err := strconv.ParseUint(number, 36, 64); err != nil || n > s.NextID {
			return fmt.Errorf("%w: id %q", ErrInvalid, id)
		}
	}
	return nil
}
