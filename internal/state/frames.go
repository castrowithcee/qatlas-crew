// The borders of panes follow apply_pane_chrome of herdr (src/ui/panes.rs), Copyright herdr contributors,
// licensed under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package state

import "encoding/json"

// Framing says how panes are framed.
type Framing struct {
	Borders string `json:"borders,omitempty"` // FrameAlways, anything else for none
}

// FrameAlways puts a border around the pane of every tab.
const FrameAlways = "always"

// UnmarshalJSON knows that an older server could leave out the borders along the
// outside, which are all that the only pane of a tab has.
func (f *Framing) UnmarshalJSON(b []byte) error {
	type plain Framing
	var in struct {
		plain
		NoOuter bool `json:"no_outer"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return err
	}
	*f = Framing(in.plain)
	if in.NoOuter {
		f.Borders = ""
	}
	return nil
}

// Framed reports whether panes have a border.
func (f Framing) Framed() bool { return f.Borders == FrameAlways }

// Inner is the room in r, the place of a pane, for its contents.
func (f Framing) Inner(r Rect) Rect {
	if f.Framed() {
		return Rect{r.X + 1, r.Y + 1, max(r.W-2, 0), max(r.H-2, 0)}
	}
	return r
}

// Reframe tells that the pane of every tab may have another size than before.
func (s *Session) Reframe() {
	for _, sp := range s.Spaces {
		for _, t := range sp.Tabs {
			s.emit(Event{Kind: EvTabResized, Space: sp.ID, Tab: t.ID})
		}
	}
}
