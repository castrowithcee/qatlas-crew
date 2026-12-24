package api

// MethodClientBackground puts the calling client into the background or back
// into the foreground. ClientAttach.Background does so from the start.
//
// A client in the background keeps getting events, but no screens and no
// images. It counts as looking at nothing, has no part in the size, focus and
// colors of panes, and is no target for commands without a view, for
// notifications, copied text or bells. Asking for one of these, such as
// pane.focus or pane.input, fails with CodeBackground. Only a worktree opens
// nevertheless, without the focus, because git may take longer than the client
// stays. A notification it has not answered yet ends with NotifyNoClient. Its
// copy mode and its drag of a selection end. A popup of its own goes on, unseen.
//
// After the answer to going into the background no screen and no image comes,
// and both sides forget those the client had. In the foreground the client is
// where it was before, or if it has never been there where the client that acted
// last was. It gets all it sees anew, the first screens possibly before the
// answer. It also counts as the client that acted last, and may be asked to come
// to the foreground again for that.
//
// Only servers with proto.CapBackground know this.
const MethodClientBackground = "client.background" // ClientBackground, State

// CodeBackground says that the client has to be in the foreground.
const CodeBackground = "background"

// ClientBackground says where a client goes.
type ClientBackground struct {
	Background bool `json:"background"`
}
