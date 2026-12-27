package state

import (
	"encoding/json"
	"fmt"
)

// maxSavedCells bounds the size of a loaded space or tab, which validation
// allocates.
const maxSavedCells = 1 << 20

func hugeSize(cols, rows int) bool {
	return cols > maxSavedCells || rows > maxSavedCells || int64(cols)*int64(rows) > maxSavedCells
}

// Saved is what outlives a restart of the server: the persistent part of a
// session and what is needed to start its panes again.
type Saved struct {
	Session *Session         `json:"session"`
	Panes   map[ID]SavedPane `json:"panes,omitempty"`
	// Names says that the session tells automatic names from given ones.
	Names bool `json:"names,omitempty"`
}

// SavedPane is how a pane is started again.
type SavedPane struct {
	Dir     string   `json:"dir,omitempty"`     // last reported
	Command []string `json:"command,omitempty"` // it was opened with, empty for the default shell
	// Program is the full screen program that was in front.
	Program []string `json:"program,omitempty"`
	// Replaced says that a shell runs in place of Command, Env that the pane had
	// variables of its own, which are not saved.
	Replaced bool `json:"replaced,omitempty"`
	Env      bool `json:"env,omitempty"`
	// Session is that of the agent in the pane, nil for none.
	Session *AgentSession `json:"session,omitempty"`
}

// AgentSession is the session an agent told about through its integration. It
// is data from outside: check it before use.
type AgentSession struct {
	Source string   `json:"source"`
	Agent  string   `json:"agent"`
	ID     string   `json:"id,omitempty"`
	Path   string   `json:"path,omitempty"`
	Resume []string `json:"resume,omitempty"` // the command that continues it
}

// UnmarshalJSON leaves s empty if it cannot be read, so that it never makes
// the saved state around it unreadable.
func (s *AgentSession) UnmarshalJSON(b []byte) error {
	type plain AgentSession
	var v plain
	if json.Unmarshal(b, &v) == nil {
		*s = AgentSession(v)
	}
	return nil
}

// Capture returns what of s is saved. It shares the spaces with s. Runtime
// data, the event number included, is left out, so that an unchanged session
// gives equal results.
func Capture(s *Session, panes map[ID]SavedPane) Saved {
	return Saved{Session: &Session{ID: s.ID, Spaces: s.Spaces, NextID: s.NextID, Recent: s.Recent}, Panes: panes, Names: true}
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
	s.dropBadAgentNames() // nothing else is lost with one
	for _, sp := range s.Spaces {
		s.fit(sp, "") // nor with a wrong size
		for _, t := range sp.Tabs {
			t.Root.keepSaved(Rect{0, 0, t.Cols, t.Rows})
		}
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
		if hugeSize(sp.Cols, sp.Rows) || checkNode(sp.Root, true) != nil {
			return fmt.Errorf("%w: broken stacks in space %q", ErrInvalid, sp.ID)
		}
		ids = append(append(ids, sp.ID), sp.stackIDs()...)
		for _, g := range sp.Groups {
			if g == nil {
				return fmt.Errorf("%w: missing group", ErrInvalid)
			}
			ids = append(ids, g.ID)
		}
		for _, t := range sp.Tabs {
			if t == nil || hugeSize(t.Cols, t.Rows) || checkNode(t.Root, false) != nil {
				return fmt.Errorf("%w: broken tab in space %q", ErrInvalid, sp.ID)
			}
			ids = append(append(ids, t.ID), t.PaneIDs()...)
		}
	}
	for id := range panes {
		ids = append(ids, id)
	}
	for _, id := range ids {
		if n, err := idNumber(id); err != nil || n > s.NextID {
			return fmt.Errorf("%w: id %q", ErrInvalid, id)
		}
	}
	return nil
}
