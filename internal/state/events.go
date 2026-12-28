package state

import "slices"

// Event kinds.
const (
	EvSpaceCreated  = "space.created"
	EvSpaceRenamed  = "space.renamed"
	EvSpaceMoved    = "space.moved"
	EvSpaceClosed   = "space.closed"
	EvSpacePinned   = "space.pinned" // or unpinned
	EvSpaceGit      = "space.git"
	EvSpaceMetadata = "space.metadata"
	EvTabCreated    = "tab.created"
	EvTabRenamed    = "tab.renamed"
	EvTabMoved      = "tab.moved"
	EvTabClosed     = "tab.closed"
	EvTabResized    = "tab.resized"
	EvStackCreated  = "stack.created" // beside another one
	EvStackClosed   = "stack.closed"  // while the space stays
	EvStacksChanged = "stacks.changed"
	EvGroupCreated  = "group.created"
	EvGroupRenamed  = "group.renamed"
	EvGroupRemoved  = "group.removed"
	EvTabGrouped    = "tab.grouped"
	EvPaneCreated   = "pane.created"
	EvPaneClosed    = "pane.closed" // before its tab, not if that is closed itself
	EvPaneRenamed   = "pane.renamed"
	EvPaneUpdated   = "pane.updated"
	EvPaneMoved     = "pane.moved" // with its tab, Space is where it is now
	EvPaneExited    = "pane.exited"
	EvPaneCleared   = "pane.cleared" // screen and scrollback, copy mode is over
	EvClientJoined  = "client.attached"
	EvClientLeft    = "client.detached"
	EvClientView    = "client.view"
	EvClientFocus   = "client.focus"
	EvNotice        = "session.notice"
	EvWindowTitle   = "client.window_title"
	EvLeftovers     = "session.leftovers"
)

// maxLog bounds the retained events.
const maxLog = 4096

// Event reports one change. Seq grows by one per event and never repeats.
type Event struct {
	Seq    uint64
	Kind   string
	Space  ID
	Tab    ID
	Pane   ID
	Group  ID
	Stack  ID // where Tab is, or the stack itself
	Client ClientID
	Code   int // exit status, EvPaneExited only
}

func (s *Session) emit(e Event) {
	s.EventSeq++
	e.Seq = s.EventSeq
	s.log = append(s.log, e)
	if len(s.log) > maxLog {
		s.log = slices.Delete(s.log, 0, len(s.log)-maxLog)
	}
}

// NoteNotice reports EvNotice: what the server tells people about the session,
// which the model does not hold, has changed.
func (s *Session) NoteNotice() { s.emit(Event{Kind: EvNotice}) }

// NoteWindowTitle reports EvWindowTitle: the title a script set has changed.
func (s *Session) NoteWindowTitle() { s.emit(Event{Kind: EvWindowTitle}) }

// EventsSince returns the events after seq. ok is false when the log no
// longer reaches back to seq, for example after a restart. The caller then
// needs a full snapshot.
func (s *Session) EventsSince(seq uint64) (events []Event, ok bool) {
	if seq > s.EventSeq {
		return nil, false
	}
	base := s.EventSeq - uint64(len(s.log))
	if seq < base {
		return nil, false
	}
	return slices.Clone(s.log[seq-base:]), true
}
