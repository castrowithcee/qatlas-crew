package api

import (
	"maps"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// MethodTabOpen opens the tab that shows the overview, files or git of a space or
// worktree group. Each has at most one of a kind: if it is open, wherever, that is
// the answer. Only servers with proto.CapTabKinds know this.
const MethodTabOpen = "tab.open" // TabOpen, TabOpened

// TabOpen names what a tab shows and for which folder: that of the space, without
// one the space used last, or of its worktree group. The server knows the folder.
type TabOpen struct {
	Kind  state.Kind `json:"kind"`
	Space state.ID   `json:"space,omitempty"`
	Group state.ID   `json:"group,omitempty"`
	Stack state.ID   `json:"stack,omitempty"` // for a new tab, as in TabCreate
	Focus bool       `json:"focus,omitempty"` // as in SpaceCreate
}

// TabOpened is the tab of TabOpen and where it is.
type TabOpened struct {
	Space       state.ID `json:"space"`
	Stack       state.ID `json:"stack"`
	Tab         state.ID `json:"tab"`
	AlreadyOpen bool     `json:"already_open,omitempty"`
}

func init() {
	maps.Copy(fieldDocs, tabOpenDocs)
	for _, key := range []string{"api.TabOpen.kind", "state.tabFields.kind", "api.LayoutTerminal.kind"} {
		values[key] = []string{string(state.KindOverview), string(state.KindFiles), string(state.KindGit)}
	}
}

var tabOpenDocs = map[string]string{
	"api.TabOpen.kind":  "what it shows: overview, files or git",
	"api.TabOpen.space": "space whose folder it shows",
	"api.TabOpen.group": "worktree group of the space whose folder it shows instead",
	"api.TabOpen.stack": "stack that gets the tab if it is new",
	"api.TabOpen.focus": "show the tab in the view",

	"api.TabOpened.space":        "space of the tab",
	"api.TabOpened.stack":        "stack of the tab",
	"api.TabOpened.tab":          "the tab",
	"api.TabOpened.already_open": "the tab was there before",

	"state.tabFields.kind":    "what the tab shows in place of a terminal, unset for one",
	"state.tabFields.dir":     "folder that a tab without a terminal shows",
	"api.LayoutTerminal.kind": "what the tab shows in place of a terminal: overview, files or git",
	"api.View.terminal":       "pane used last in the space, if the tab in view has none",
}
