package api

import "github.com/castrowithcee/qatlas-crew/internal/state"

const (
	// MethodPaneCopyMode moves in the output of a pane with keys, selects and
	// searches. The server shows the cursor of the mode as that of the pane.
	MethodPaneCopyMode = "pane.copy_mode" // PaneCopy, CopyResult
	// MethodPaneEditScrollback opens the output of a pane in the editor of the
	// user, in a pane over the whole tab.
	MethodPaneEditScrollback = "pane.edit_scrollback" // PaneScrollback, ScrollbackEditing
)

// The steps of PaneCopy. CopyMotions lists those that move the cursor.
const (
	CopyStart       = "start"
	CopyStop        = "stop"
	CopySelect      = "select"
	CopySelectLines = "select_lines"
	CopyUnselect    = "unselect"
	CopyFind        = "search"
	CopyYank        = "copy"
)

// CopyMotions are the cursor motions of PaneCopy.
var CopyMotions = []string{
	"left", "right", "up", "down", "line_start", "line_end", "first_non_blank", "page_up", "page_down",
	"half_page_up", "half_page_down", "top", "bottom", "paragraph_up", "paragraph_down", "next_word",
	"previous_word", "word_end", "next_big_word", "previous_big_word", "big_word_end",
}

// PaneCopy takes one step in the copy mode of a pane. Text and Backward are for
// search, an empty Text ends it. Copy returns the selected text and leaves the mode.
type PaneCopy struct {
	Pane     state.ID `json:"pane"`
	Do       string   `json:"do"`
	Text     string   `json:"text,omitempty"`
	Backward bool     `json:"backward,omitempty"`
}

// CopyResult is what a step found.
type CopyResult struct {
	Text  string `json:"text,omitempty"`
	Found bool   `json:"found,omitempty"`
	// Index counts from 1, oldest first. Total stops counting at a limit, More
	// says that there are further matches.
	Index int  `json:"index,omitempty"`
	Total int  `json:"total,omitempty"`
	More  bool `json:"more,omitempty"`
}

// PaneScrollback asks to edit the output of a pane.
type PaneScrollback struct {
	Pane  state.ID `json:"pane"`
	Focus bool     `json:"focus,omitempty"`
}

// ScrollbackEditing is the pane of the editor, or why none was started.
type ScrollbackEditing struct {
	Pane   state.ID `json:"pane,omitempty"`
	Reason string   `json:"reason,omitempty"`
}
