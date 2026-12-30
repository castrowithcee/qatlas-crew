package api

import (
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// Entry names an event, an error code or a capability of the protocol.
type Entry struct {
	Name    string `json:"name"`
	Summary string `json:"summary"`
}

// Events lists every event a server sends. All but EventReset carry an Event.
// A new event needs an entry here.
var Events = []Entry{
	{state.EvSpaceCreated, "a space was added"},
	{state.EvSpaceRenamed, "a space has a new name"},
	{state.EvSpaceMoved, "a space has a new position"},
	{state.EvSpaceClosed, "a space is gone"},
	{state.EvSpacePinned, "a space was pinned or unpinned"},
	{state.EvSpaceGit, "the git state or folder summary of a space changed"},
	{state.EvSpaceMetadata, "what scripts report about a space changed"},
	{state.EvWindowTitle, "a script set or cleared the title of the windows"},
	{state.EvTabCreated, "a tab was added"},
	{state.EvTabRenamed, "a tab has a new name"},
	{state.EvTabMoved, "a tab has a new place"},
	{state.EvTabClosed, "a tab is gone"},
	{state.EvTabResized, "a tab has a new size"},
	{state.EvStackCreated, "a stack was split off another one"},
	{state.EvStackClosed, "a stack without tabs is gone"},
	{state.EvStacksChanged, "the stacks of a space have other places or sizes, or one shows alone, or no longer"},
	{state.EvGroupCreated, "a worktree group was added"},
	{state.EvGroupRenamed, "a worktree group has a new name"},
	{state.EvGroupRemoved, "a worktree group is gone"},
	{state.EvTabGrouped, "a tab moved into or out of a group"},
	{state.EvPaneCreated, "a pane was added"},
	{state.EvPaneClosed, "a pane was closed and goes with its tab"},
	{state.EvPaneRenamed, "a pane has a new name"},
	{state.EvPaneUpdated, "what the server knows about a pane changed"},
	{state.EvPaneMoved, "a pane moved with its tab, space and stack are where it is now"},
	{state.EvPaneCleared, "the screen and scrollback of a pane were cleared"},
	{state.EvPaneExited, "the program of a pane ended"},
	{state.EvClientJoined, "a client attached"},
	{state.EvClientLeft, "a client detached"},
	{state.EvClientView, "a client looks at something else"},
	{state.EvClientFocus, "a client focused another pane"},
	{state.EvNotice, "the notice about the session changed"},
	{state.EvLeftovers, "processes are left after a close by a script or the end of a program, pane is one of the closed"},
	{EventReset, "events are lost, read the state again; it carries no data"},
	{EventClipboard, "a program copied text"},
	{EventBell, "a program rang the bell"},
	{EventCommandEnded, "a popup closed or a background command failed"},
	{EventPaneGit, "the git state of the focused pane changed"},
	{EventTerminalClosed, "the connection to the terminal of a pane ended, text says why"},
	{EventNotification, "a notification for the client to show"},
	{EventHandover, "another server is about to take over the session"},
}

// Errors lists every error code. A new code needs an entry here.
var Errors = []Entry{
	{CodeNotFound, "no such object"},
	{CodeInvalid, "the arguments are not acceptable"},
	{CodeUnknownMethod, "the server does not know the method"},
	{CodeNotAttached, "the method needs an attached client"},
	{CodeBackground, "the client has to be in the foreground"},
	{CodeInputFull, "the program does not read, the input was dropped"},
	{CodeNotRunning, "the pane has no program"},
	{CodeStopping, "the server is stopping"},
	{CodeBusy, "something runs that would end with the server, so it stays"},
	{CodeTooLarge, "the answer does not fit into a frame"},
	{CodeInternal, "an unexpected failure of the server"},
	{CodeTimeout, "a wait ran out of time"},
	{CodePaneEnded, "the program ended or the pane was closed during a wait"},
	{CodeAmbiguous, "the target names several agents"},
	{CodeAgentEnded, "the agent of a wait is gone, or another one is there"},
	{CodeNameTaken, "another agent of the session has the name"},
	{CodeAgentBlocked, "the agent asks something, which only an answer ends"},
	{CodeAgentNotReady, "the agent is starting, or another program is in front of it"},
	{CodeAgentKind, "another agent than the wanted one has started"},
	{CodePromptStalled, "the agent did not react to the prompt"},
	{CodeNoAgent, "the pane has no agent whose prompt can be edited"},
	{CodePromptRefused, "the prompt was not read or written, the message says why"},
	{CodePromptUnsent, "the text is in the input field of the agent but was not sent off"},
	{CodePaneBusy, "a prompt is read or written, the input was dropped"},
	{CodeNoRights, "the user of the server may not do this, sudo may help"},
	{CodeSudoWrong, "sudo took none of the passwords"},
	{CodeSudoUnavailable, "sudo cannot be used here, the message says why"},
	{CodeSudoClosed, "no sudo is open on this connection: never opened, over or ended"},
	{proto.CodeHandshakeFailed, "the negotiation failed, the connection ends"},
}

// Capabilities lists what a client and a server may agree on.
var Capabilities = []Entry{
	{proto.CapScreenDelta, "screen frames as changes against a base revision"},
	{proto.CapPixelMouse, "screen frames say that a program wants the mouse in pixels"},
	{proto.CapAllKeys, "screen frames say that a program wants every key as an escape code"},
	{proto.CapScreenImages, "image and placement frames"},
	{proto.CapScreenLinks, "screen frames carry the hyperlinks of their cells"},
	{proto.CapScreenMatches, "screen frames mark what a search found"},
	{proto.CapCursorDefault, "screen frames say that the cursor has the shape of the terminal of the user"},
	{proto.CapPasteGuard, "input can be refused if the program does not take pasted text as such"},
	{proto.CapPasteImage, "an image of the clipboard can be sent to the machine of the server"},
	{proto.CapNotify, "the server hands a client notifications to show"},
	{proto.CapBackground, "a client may go into the background"},
	{proto.CapHandover, "the server tells a client before another one takes over"},
	{proto.CapPaneInset, "a client can keep columns at the right of a pane free"},
	{proto.CapPaneInsetRows, "a client can keep rows at the bottom of a pane free too"},
	{proto.CapTransfer, "the server copies files and folders to and from other machines"},
	{proto.CapFileSums, "the server computes checksums of its files, to compare folders"},
	{proto.CapFilesReadable, "the server says which of its files can be read, to compare folders"},
	{proto.CapScripts, "the server keeps scripts of another machine as files that its panes can run"},
	{proto.CapTabKinds, "a tab can show an overview, files, git or a file in place of a terminal"},
	{proto.CapTabMirrors, "a tab can show the terminal of a tab in another space"},
	{proto.CapTabDiffs, "a tab can show the diff or commit that is chosen in git"},
	{proto.CapFilesUndo, "creating, renaming, moving and copying files can be undone on the connection that did it"},
	{proto.CapFilesTrash, "files can be put into the trash, which can be listed, restored from and emptied"},
	{proto.CapFilesUsage, "what takes the room in a folder can be counted"},
	{proto.CapFilesRenameMany, "several files can be renamed at once"},
	{proto.CapFilesCopy, "the server copies and moves files within its machine by itself"},
	{proto.CapFilesPermissions, "owner, group and permissions of files can be changed, but not on Windows"},
	{proto.CapFilesSecurity, "owner, attributes and access lists of files can be changed on Windows"},
	{proto.CapFilesSudo, "all changes of files, their undo, the trash of root and lists of folders can use sudo"},
	{proto.CapGitBlame, "the server tells who changed each line of a file"},
	{proto.CapGitClone, "the server clones repositories and opens them as spaces"},
	{proto.CapGitCompare, "the server compares two commits or branches"},
}
