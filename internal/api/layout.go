package api

import "github.com/castrowithcee/qatlas-crew/internal/state"

// Methods that save the arrangement of stacks and tabs and build it again. Next
// to each: arguments, result.
const (
	// MethodLayoutExport describes a tab, or all stacks of a space with their tabs.
	MethodLayoutExport = "layout.export" // Target, Layout
	// MethodLayoutApply builds the stacks and tabs of a layout. It closes nothing
	// but the tab it is told to replace.
	MethodLayoutApply = "layout.apply" // LayoutApply, LayoutApplied
)

// LayoutFormat is the number of the format of a Layout. LayoutFormatPanes, whose
// tabs are split into panes, can still be applied.
const (
	LayoutFormat      = 2
	LayoutFormatPanes = 1
)

// Limits of a layout that is applied.
const (
	MaxLayoutBytes    = 256 << 10
	MaxLayoutStacks   = 24
	MaxLayoutTabs     = 64 // of format 1
	MaxLayoutTabPanes = 24 // of format 1
	MaxLayoutPanes    = 128
	MaxLayoutDepth    = 16
	MaxLayoutText     = 8 << 10 // of one argument or variable
)

// Layout is the arrangement of the stacks and tabs of a space, or one tab. Root is
// for LayoutFormat, Tabs for LayoutFormatPanes.
type Layout struct {
	Format int          `json:"format"`
	Name   string       `json:"name,omitempty"` // of the space, for a new one
	Root   *LayoutStack `json:"root,omitempty"`
	Tabs   []LayoutTab  `json:"tabs,omitempty"`
}

// LayoutStack is a split (Direction set, with First and Second) or a stack with
// at least one tab.
type LayoutStack struct {
	// Direction is "right" for a split side by side, "down" for one above the other.
	Direction string       `json:"direction,omitempty"`
	Ratio     float64      `json:"ratio,omitempty"` // share of First
	First     *LayoutStack `json:"first,omitempty"`
	Second    *LayoutStack `json:"second,omitempty"`

	Tabs []LayoutTerminal `json:"tabs,omitempty"`
}

// LayoutTerminal is a tab of a LayoutStack with its pane, or of another Kind with only
// a name, a folder and for a file its Path below that.
type LayoutTerminal struct {
	Kind     state.Kind `json:"kind,omitempty"`
	Name     string     `json:"name,omitempty"`
	PaneName string     `json:"pane_name,omitempty"`
	Dir      string     `json:"dir,omitempty"`
	Path     string     `json:"path,omitempty"`
	Command  []string   `json:"command,omitempty"` // empty for the default shell
	Env      []string   `json:"env,omitempty"`     // as in Launch, never exported
}

// LayoutTab is one tab of a Layout of LayoutFormatPanes. Its panes become stacks.
type LayoutTab struct {
	Name string     `json:"name,omitempty"`
	Root LayoutNode `json:"root"`
}

// LayoutNode is a split, as in LayoutStack, or a pane.
type LayoutNode struct {
	Direction string      `json:"direction,omitempty"`
	Ratio     float64     `json:"ratio,omitempty"`
	First     *LayoutNode `json:"first,omitempty"`
	Second    *LayoutNode `json:"second,omitempty"`

	Name    string   `json:"name,omitempty"`
	Dir     string   `json:"dir,omitempty"`
	Command []string `json:"command,omitempty"`
	Env     []string `json:"env,omitempty"`
}

// LayoutApply adds a layout to a space, to a new space, or puts it in the place of
// a tab, whose program ends. Exactly one of Space, Tab and NewSpace is given. The
// tabs of the first stack of the layout go into a stack that is there: the active
// one of the space, or that of the tab. The others get stacks beside it.
type LayoutApply struct {
	Space    state.ID `json:"space,omitempty"`
	Tab      state.ID `json:"tab,omitempty"`
	NewSpace bool     `json:"new_space,omitempty"`
	Focus    bool     `json:"focus,omitempty"` // as in SpaceCreate
	Layout   Layout   `json:"layout"`
}

// LayoutApplied names what LayoutApply created, in the order of the layout. Each
// tab has the pane at the same place in Panes, empty for one without a terminal. In
// place of such a tab that the space has already, that one is named.
type LayoutApplied struct {
	Space state.ID   `json:"space"`
	Tabs  []state.ID `json:"tabs"`
	Panes []state.ID `json:"panes"`
}
