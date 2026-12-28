package api

import (
	"maps"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// MethodTabOpen opens the tab that shows the overview, files, git or diffs of a space or
// worktree group, a file, or as a mirror the terminal of a tab in another space. Each has
// at most one of a kind, of a file and of a terminal: if it is open, wherever, that is the
// answer, and it stays where it is. Only servers with proto.CapTabKinds know this,
// mirrors and Of only those with proto.CapTabMirrors, and diffs only those with
// proto.CapTabDiffs.
const MethodTabOpen = "tab.open" // TabOpen, TabOpened

// TabOpen names what a tab shows and for which folder: that of the space, without
// one the space used last, or of its worktree group. The server knows the folder. Only
// a file has a Path, and can be below another folder.
//
// Of names a pane or a tab. A mirror shows its terminal, which is in another space. It may
// be that space too, for the terminal used last there. The overview, files, git and diffs are
// for the folder it is in, in place of that of the space: a space can have one of each for
// every such folder. If it is the folder of the space or one of its worktrees after all, the
// tab is the one for that.
//
// A new tab goes to the end of Stack, or to Index there, or with Side into a new stack on
// that side of it, with Ratio as in StackSplit. Without Stack that is the active one.
type TabOpen struct {
	Kind  state.Kind `json:"kind"`
	Space state.ID   `json:"space,omitempty"`
	Group state.ID   `json:"group,omitempty"`
	Dir   string     `json:"dir,omitempty"`
	Path  string     `json:"path,omitempty"`
	Of    state.ID   `json:"of,omitempty"`
	Stack state.ID   `json:"stack,omitempty"` // for a new tab, as in TabCreate
	Index *int       `json:"index,omitempty"`
	Side  string     `json:"side,omitempty"` // Left, Right, Up or Down
	Ratio float64    `json:"ratio,omitempty"`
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
	kinds := []string{string(state.KindOverview), string(state.KindFiles), string(state.KindGit), string(state.KindFile)}
	values["api.LayoutTerminal.kind"] = kinds
	for _, key := range []string{"api.TabOpen.kind", "state.tabFields.kind"} {
		values[key] = append(slices.Clone(kinds), string(state.KindDiff), string(state.KindMirror))
	}
	values["api.TabOpen.side"] = sides
}

var tabOpenDocs = map[string]string{
	"api.TabOpen.kind":  "what it shows: overview, files, git, file, diff or mirror; diff is what is chosen in git, mirror the terminal of another space",
	"api.TabOpen.space": "space whose folder it shows",
	"api.TabOpen.group": "worktree group of the space whose folder it shows instead",
	"api.TabOpen.dir":   "folder of the file, if not that of the space",
	"api.TabOpen.path":  "the file to show, below the folder",
	"api.TabOpen.of":    "pane of another space to mirror, or whose folder to show in place of that of the space",
	"api.TabOpen.stack": "stack that gets the tab if it is new",
	"api.TabOpen.index": "position of a new tab in the stack, from 0, in place of the end",
	"api.TabOpen.side":  "side of the stack for a new stack with a new tab: left, right, up or down",
	"api.TabOpen.ratio": "share of the split stack for the new one, 0 for the default",
	"api.TabOpen.focus": "show the tab in the view",

	"api.TabOpened.space":        "space of the tab",
	"api.TabOpened.stack":        "stack of the tab",
	"api.TabOpened.tab":          "the tab",
	"api.TabOpened.already_open": "the tab was there before",

	"state.tabFields.kind":    "what the tab shows in place of a terminal, unset for one",
	"state.tabFields.dir":     "folder that a tab without a terminal shows",
	"state.tabFields.path":    "file below dir that the tab shows",
	"state.tabFields.of":      "pane of another space whose terminal a mirror shows",
	"state.tabFields.away":    "dir is another folder than that of the space",
	"state.Pane.place":        "mirror whose room decides the size of the terminal, unset for the tab of the pane",
	"api.LayoutTerminal.kind": "what the tab shows in place of a terminal: overview, files, git or file",
	"api.LayoutTerminal.path": "file below dir that a tab of kind file shows",
	"api.View.terminal":       "pane used last in the space, if the tab in view has none",
}
