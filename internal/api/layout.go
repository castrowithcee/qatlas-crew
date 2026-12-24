package api

import "github.com/castrowithcee/qatlas-crew/internal/state"

// Methods that save the arrangement of tabs and panes and build it again. Next
// to each: arguments, result.
const (
	// MethodLayoutExport describes a tab, or all tabs of a space.
	MethodLayoutExport = "layout.export" // Target, Layout
	// MethodLayoutApply builds the tabs of a layout. It closes nothing but the
	// tab it is told to replace.
	MethodLayoutApply = "layout.apply" // LayoutApply, LayoutApplied
)

// LayoutFormat is the number of the format of a Layout.
const LayoutFormat = 1

// Limits of a layout that is applied.
const (
	MaxLayoutBytes    = 256 << 10
	MaxLayoutTabs     = 64
	MaxLayoutTabPanes = 24
	MaxLayoutPanes    = 128
	MaxLayoutDepth    = 16
	MaxLayoutText     = 8 << 10 // of one argument or variable
)

// Layout is the arrangement of the tabs of a space, or of one tab.
type Layout struct {
	Format int         `json:"format"`
	Name   string      `json:"name,omitempty"` // of the space, for a new one
	Tabs   []LayoutTab `json:"tabs"`
}

// LayoutTab is one tab of a Layout.
type LayoutTab struct {
	Name string     `json:"name,omitempty"`
	Root LayoutNode `json:"root"`
}

// LayoutNode is a split (Direction set, with First and Second) or a pane.
type LayoutNode struct {
	// Direction is "right" for a split side by side, "down" for one above the other.
	Direction string      `json:"direction,omitempty"`
	Ratio     float64     `json:"ratio,omitempty"` // share of First
	First     *LayoutNode `json:"first,omitempty"`
	Second    *LayoutNode `json:"second,omitempty"`

	Name    string   `json:"name,omitempty"`
	Dir     string   `json:"dir,omitempty"`
	Command []string `json:"command,omitempty"` // empty for the default shell
	Env     []string `json:"env,omitempty"`     // as in Launch, never exported
}

// LayoutApply adds the tabs of a layout to a space, to a new space, or puts the
// one tab of a layout in the place of a tab, whose programs end. Exactly one of
// Space, Tab and NewSpace is given.
type LayoutApply struct {
	Space    state.ID `json:"space,omitempty"`
	Tab      state.ID `json:"tab,omitempty"`
	NewSpace bool     `json:"new_space,omitempty"`
	Focus    bool     `json:"focus,omitempty"` // as in SpaceCreate
	Layout   Layout   `json:"layout"`
}

// LayoutApplied names what LayoutApply created, in the order of the layout.
type LayoutApplied struct {
	Space state.ID   `json:"space"`
	Tabs  []state.ID `json:"tabs"`
	Panes []state.ID `json:"panes"`
}
