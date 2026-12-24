package api

import "github.com/castrowithcee/qatlas-crew/internal/proto"

// ViewNeed says whose view a method works on.
type ViewNeed string

// The needs of a method.
const (
	NoView  ViewNeed = ""
	OwnView ViewNeed = "own" // the connection has to be attached
	AnyView ViewNeed = "any" // the caller's view, without one that of the client that acted last
)

// Kind is what the ID argument of a command names.
type Kind string

// The kinds of IDs.
const (
	KindSpace Kind = "space"
	KindTab   Kind = "tab"
	KindPane  Kind = "pane"
	KindAgent Kind = "agent" // a target that the server resolves
)

// Method describes a method of the server. Args and Result are zero values of
// their types, nil for none. A new method needs one entry here, and fieldDocs
// entries for fields that are new.
type Method struct {
	Name    string
	Summary string
	Args    any
	Result  any
	View    ViewNeed
	Command *Command // nil without a command of qcrew
}

// Command is the command of a method. The field IDField of the arguments is its
// positional argument. A field "command" takes what follows "--". All other
// fields become flags named after them, with dashes for underscores.
type Command struct {
	Path     string // such as "pane split"
	Target   Kind   // empty without IDField
	IDField  string // JSON name
	Explicit bool   // the target has no default, for commands that destroy
	Required []string
	Choices  map[string][]string // allowed values of string fields
	// Args are fields that follow the target as positional arguments, all of
	// them needed. "index" is typed as a position that counts from 1.
	Args []string
	// IDFlags are fields that name another object. They take a short form too.
	// A space of a tab command defaults to that of the tab.
	IDFlags map[string]Kind
	OneOf   []string // exactly one of these flags is given
	// Elsewhere lets the target be left out outside of a pane too, the server
	// then picks it.
	Elsewhere bool
	// Variant marks a method that the command of another one with the same
	// path calls.
	Variant bool
	Example string
}

var sides = map[string][]string{"direction": {Left, Right, Up, Down}}

// Methods lists every method of the server.
var Methods = []Method{
	{Name: MethodServerStop, Summary: "Stop the server with all its programs"},
	{Name: MethodServerHandover, Summary: "End the server and leave its programs running for the next one"},
	{Name: MethodStateGet, Summary: "Read the spaces, tabs and panes of the session", Result: State{}},
	{Name: MethodClientAttach, Summary: "Give the connection a view of its own, with screens and events",
		Args: ClientAttach{}, Result: State{}},
	{Name: MethodClientResize, Summary: "Change the size of the view", Args: Size{}, View: OwnView},
	{Name: proto.MethodScreenResync, Summary: "Ask for the full screen of a pane", Args: Target{}, View: OwnView},
	{Name: MethodSpaceCreate, Summary: "Create a space with one tab and pane", Args: SpaceCreate{}, Result: Created{},
		Command: &Command{Path: "space create", Example: "qcrew space create --name build -- make watch"}},
	{Name: MethodDirList, Summary: "List the folders in a folder of the server's machine", Args: DirList{}, Result: Dirs{}},
	{Name: MethodFilesList, Summary: "List a folder below the folder of a space", Args: FilesList{}, Result: FileList{}},
	{Name: MethodFilesRead, Summary: "Read a text file", Args: FilesRead{}, Result: FileContent{}},
	{Name: MethodFilesFind, Summary: "Find files by name", Args: FilesSearch{}, Result: FileMatches{}},
	{Name: MethodFilesGrep, Summary: "Find lines in files", Args: FilesSearch{}, Result: FileMatches{}},
	{Name: MethodFilesMarks, Summary: "Read the git marks of a folder", Args: FilesMarks{}, Result: FileMarks{}},
	{Name: MethodGitRepos, Summary: "List the repositories in the folder of a space", Args: GitReposList{}, Result: GitRepos{}},
	{Name: MethodOverviewRepo, Summary: "Read how a repository stands", Args: GitAt{}, Result: OverviewRepo{}},
	{Name: MethodOverviewCode, Summary: "Count the code lines of a repository", Args: GitAt{}, Result: OverviewCode{}},
	{Name: MethodGitStatus, Summary: "Read the changes of a repository", Args: GitStatusRead{}, Result: GitStatus{}},
	{Name: MethodGitDiff, Summary: "Read the diff of a change", Args: GitDiffRead{}, Result: GitDiff{}},
	{Name: MethodGitLog, Summary: "Read a page of the history", Args: GitLogRead{}, Result: GitHistory{}},
	{Name: MethodGitCommit, Summary: "Read a commit and the files it changes", Args: GitCommitRead{}, Result: GitCommitFiles{}},
	{Name: MethodGitCommitDiff, Summary: "Read the diff of a file in a commit", Args: GitCommitDiffRead{}, Result: GitDiff{}},
	{Name: MethodGitBranches, Summary: "List the branches of a repository", Args: GitBranchesRead{}, Result: GitBranches{}},
	{Name: MethodGitWorktrees, Summary: "List the worktrees of the repository of a space", Args: WorktreesRead{}, Result: GitWorktrees{},
		Command: &Command{Path: "worktree list", Example: "qcrew worktree list --cwd ."}},
	{Name: MethodGitWorktreeSuggest, Summary: "Suggest a branch and a folder for a new worktree",
		Args: WorktreeSuggest{}, Result: WorktreeSuggestion{}},
	{Name: MethodGitWorktreeCreate, Summary: "Create a worktree and open it as a group", Args: WorktreeCreate{}, Result: WorktreeOpened{},
		Command: &Command{Path: "worktree create", Example: "qcrew worktree create --branch fix-login --base main"}},
	{Name: MethodGitWorktreeOpen, Summary: "Open a worktree as a group, or show the group it has", Args: WorktreeOpen{}, Result: WorktreeOpened{},
		Command: &Command{Path: "worktree open", Example: "qcrew worktree open --branch fix-login --focus"}},
	{Name: MethodGitWorktreeCheck, Summary: "Read what removing a worktree would end and lose", Args: WorktreeAt{}, Result: WorktreeCheck{}},
	{Name: MethodGitWorktreeRemove, Summary: "Remove a worktree and keep its branch", Args: WorktreeRemove{}, Result: WorktreeRemoved{},
		Command: &Command{Path: "worktree remove", Example: "qcrew worktree remove --space gr_5"}},
	{Name: MethodGroupClose, Summary: "Close a worktree group and end its programs, the folder stays", Args: Target{}},
	{Name: MethodGitStage, Summary: "Stage a file or all changes", Args: GitFiles{}},
	{Name: MethodGitUnstage, Summary: "Take a file or everything out of the next commit", Args: GitFiles{}},
	{Name: MethodGitLines, Summary: "Stage or take back lines of a diff", Args: GitLines{}},
	{Name: MethodGitDiscard, Summary: "Discard the unstaged changes of a file", Args: GitDiscard{}},
	{Name: MethodGitCommitLast, Summary: "Read the message of the last commit", Args: GitAt{}, Result: GitLast{}},
	{Name: MethodGitCommitCreate, Summary: "Commit what is staged, or amend the last commit", Args: GitCommitCreate{},
		Result: GitCommitted{}},
	{Name: MethodGitBranchCreate, Summary: "Create a branch and switch to it", Args: GitBranchCreate{}, Result: GitDone{}},
	{Name: MethodGitBranchSwitch, Summary: "Switch to a branch", Args: GitBranchSwitch{}, Result: GitDone{}},
	{Name: MethodGitStashList, Summary: "List the stash of a repository", Args: GitStashRead{}, Result: GitStashes{}},
	{Name: MethodGitStashPush, Summary: "Stash the changes", Args: GitStashPush{}, Result: GitDone{}},
	{Name: MethodGitStashApply, Summary: "Apply a stash and keep it", Args: GitStashUse{}, Result: GitDone{}},
	{Name: MethodGitStashPop, Summary: "Apply a stash and drop it", Args: GitStashUse{}, Result: GitDone{}},
	{Name: MethodGitStashDrop, Summary: "Delete a stash", Args: GitStashUse{}, Result: GitDone{}},
	{Name: MethodGitFetch, Summary: "Start fetching from the remotes", Args: GitAt{}, Result: GitStarted{}},
	{Name: MethodGitPull, Summary: "Start pulling the branch", Args: GitSync{}, Result: GitStarted{}},
	{Name: MethodGitPush, Summary: "Start pushing the branch, never by force", Args: GitSync{}, Result: GitStarted{}},
	{Name: MethodGitJobRead, Summary: "Read the output of a fetch, pull or push", Args: GitJobRead{}, Result: GitJob{}},
	{Name: MethodGitJobCancel, Summary: "Stop a fetch, pull or push", Args: GitJobRef{}},
	{Name: MethodFilesWrite, Summary: "Save the text of a file", Args: FilesWrite{}, Result: FileWritten{}},
	{Name: MethodFilesCreate, Summary: "Create a file or a folder", Args: FilesCreate{}, Result: FileCreated{}},
	{Name: MethodFilesRename, Summary: "Rename a file or a folder", Args: FilesRename{}, Result: FileRenamed{}},
	{Name: MethodFilesCount, Summary: "Count what a folder holds", Args: FilesAt{}, Result: FileCount{}},
	{Name: MethodFilesRemove, Summary: "Remove a file, a link or a folder", Args: FilesRemove{}, Result: FileRemoved{}},
	{Name: MethodDraftWrite, Summary: "Keep the unsaved text of a file", Args: DraftWrite{}, Result: DraftStored{}},
	{Name: MethodDraftRead, Summary: "Read the unsaved text of a file", Args: FilesAt{}, Result: Draft{}},
	{Name: MethodDraftDrop, Summary: "Forget the unsaved text of a file", Args: FilesAt{}, Result: DraftStored{}},
	{Name: MethodFilesEdit, Summary: "Edit a file in $EDITOR in a pane, if the settings ask for it", Args: FilesEdit{}, Result: FileEditing{}},
	{Name: MethodSpaceClose, Summary: "Close a space and end its programs", Args: Target{},
		Command: &Command{Path: "space close", Target: KindSpace, IDField: "id", Explicit: true,
			Example: "qcrew space close w2"}},
	{Name: MethodSpaceSelect, Summary: "Show a space in the view", Args: Target{}, View: AnyView,
		Command: &Command{Path: "space focus", Target: KindSpace, IDField: "id", Example: "qcrew space focus w2"}},
	{Name: MethodSpaceRename, Summary: "Rename a space", Args: Rename{},
		Command: &Command{Path: "space rename", Target: KindSpace, IDField: "id", Args: []string{"name"},
			Example: "qcrew space rename w1 build"}},
	{Name: MethodSpaceMove, Summary: "Move a space to a position in the list, within the pinned or the other spaces", Args: SpaceMove{},
		Command: &Command{Path: "space move", Target: KindSpace, IDField: "id", Args: []string{"index"},
			Example: "qcrew space move w2 1"}},
	{Name: MethodSpacePin, Summary: "Pin a space above the others", Args: Target{},
		Command: &Command{Path: "space pin", Target: KindSpace, IDField: "id", Example: "qcrew space pin w2"}},
	{Name: MethodSpaceUnpin, Summary: "Unpin a space", Args: Target{},
		Command: &Command{Path: "space unpin", Target: KindSpace, IDField: "id", Example: "qcrew space unpin w2"}},
	{Name: MethodTabCreate, Summary: "Create a tab with one pane, outside a pane without SPACE in the space used last", Args: TabCreate{}, Result: Created{},
		Command: &Command{Path: "tab create", Target: KindSpace, IDField: "space", Elsewhere: true,
			Example: "qcrew tab create w1 --name logs"}},
	{Name: MethodTabClose, Summary: "Close a tab and end its programs", Args: Target{},
		Command: &Command{Path: "tab close", Target: KindTab, IDField: "id", Explicit: true,
			Example: "qcrew tab close w1:t2"}},
	{Name: MethodTabSelect, Summary: "Show a tab in the view", Args: Target{}, View: AnyView,
		Command: &Command{Path: "tab focus", Target: KindTab, IDField: "id", Example: "qcrew tab focus w1:t2"}},
	{Name: MethodTabRename, Summary: "Rename a tab", Args: Rename{},
		Command: &Command{Path: "tab rename", Target: KindTab, IDField: "id", Args: []string{"name"},
			Example: "qcrew tab rename w1:t2 logs"}},
	{Name: MethodTabMove, Summary: "Move a tab to a position, in its space or another one", Args: TabMove{},
		Command: &Command{Path: "tab move", Target: KindTab, IDField: "id", Args: []string{"index"},
			IDFlags: map[string]Kind{"space": KindSpace}, Example: "qcrew tab move w1:t2 1 --space w2"}},
	{Name: MethodPaneSplit, Summary: "Add a pane next to another one", Args: PaneSplit{}, Result: Created{},
		Command: &Command{Path: "pane split", Target: KindPane, IDField: "pane", Required: []string{"direction"},
			Choices: sides, Example: "qcrew pane split w1:p1 --direction down -- htop"}},
	{Name: MethodCloseCheck, Summary: "Read what closing a tab or pane would end", Args: Target{}, Result: CloseCheck{}},
	{Name: MethodPaneClose, Summary: "Close a pane and end its program", Args: Target{},
		Command: &Command{Path: "pane close", Target: KindPane, IDField: "id", Explicit: true,
			Example: "qcrew pane close w1:p2"}},
	{Name: MethodPaneRetry, Summary: "Start the program of a pane again after a failed start", Args: Target{},
		Command: &Command{Path: "pane retry", Target: KindPane, IDField: "id", Example: "qcrew pane retry w1:p2"}},
	{Name: MethodPaneFocus, Summary: "Focus a pane in the view", Args: Target{}, View: AnyView,
		Command: &Command{Path: "pane focus", Target: KindPane, IDField: "id", Example: "qcrew pane focus w1:p2"}},
	{Name: MethodPaneFocusDirection, Summary: "Focus the pane next to another one", Args: PaneDirection{},
		Result: Target{}, View: AnyView, Command: &Command{Path: "pane focus", Target: KindPane, IDField: "pane",
			Variant: true, Choices: sides, Example: "qcrew pane focus --direction left"}},
	{Name: MethodPaneRename, Summary: "Name a pane, empty for no name", Args: Rename{},
		Command: &Command{Path: "pane rename", Target: KindPane, IDField: "id", Args: []string{"name"},
			Example: "qcrew pane rename w1:p2 server"}},
	{Name: MethodPaneSwap, Summary: "Swap a pane with another one of its tab", Args: PaneSwap{},
		Command: &Command{Path: "pane swap", Target: KindPane, IDField: "pane",
			IDFlags: map[string]Kind{"with": KindPane}, OneOf: []string{"with", "direction"}, Choices: sides,
			Example: "qcrew pane swap w1:p1 --direction right"}},
	{Name: MethodPaneMove, Summary: "Move a pane to another tab, a new tab or a new space", Args: PaneMove{},
		Result: Created{}, Command: &Command{Path: "pane move", Target: KindPane, IDField: "pane",
			IDFlags: map[string]Kind{"tab": KindTab, "space": KindSpace, "target": KindPane},
			OneOf:   []string{"tab", "space", "new_space"}, Choices: sides,
			Example: "qcrew pane move w1:p2 --tab w1:t2 --direction down"}},
	{Name: MethodPaneFocusLast, Summary: "Focus the pane used before this one", View: AnyView},
	{Name: MethodPaneRatio, Summary: "Move the border on one side of a pane", Args: PaneRatio{},
		Command: &Command{Path: "pane resize", Target: KindPane, IDField: "pane", Required: []string{"side", "ratio"},
			Choices: map[string][]string{"side": {Left, Right, Up, Down}},
			Example: "qcrew pane resize w1:p1 --side right --ratio 0.7"}},
	{Name: MethodPaneZoom, Summary: "Zoom a pane to the whole tab, or back", Args: Target{},
		Command: &Command{Path: "pane zoom", Target: KindPane, IDField: "id", Example: "qcrew pane zoom w1:p2"}},
	{Name: MethodPaneClear, Summary: "Clear screen and scrollback of a pane but the line of the cursor", Args: Target{},
		Command: &Command{Path: "pane clear", Target: KindPane, IDField: "id", Example: "qcrew pane clear w1:p2"}},
	{Name: MethodPaneKey, Summary: "Send key presses to a pane", Args: PaneKey{},
		Command: &Command{Path: "pane keys", Target: KindPane, IDField: "pane",
			Example: "qcrew pane keys w1:p2 ctrl+c up enter"}},
	{Name: MethodPanePaste, Summary: "Paste text into a pane", Args: PanePaste{},
		Command: &Command{Path: "pane paste", Target: KindPane, IDField: "pane",
			Example: "qcrew pane paste w1:p2 'two lines'"}},
	{Name: MethodPathOf, Summary: "Read the full path of a folder or file", Args: PathAt{}, Result: FullPath{}},
	{Name: MethodPaneMouse, Summary: "Send a mouse event to a pane", Args: PaneMouse{}, Result: MouseResult{}},
	{Name: MethodPaneScroll, Summary: "Scroll the view of a pane by lines", Args: PaneScroll{}},
	{Name: MethodPaneScrollTo, Summary: "Scroll the view of a pane to an offset", Args: PaneScrollTo{}},
	{Name: MethodPaneSelectBegin, Summary: "Start a selection", Args: PaneSelectBegin{}, Result: Selected{}},
	{Name: MethodPaneSelectExtend, Summary: "Extend the selection", Args: PaneCell{}, Result: Selected{}},
	{Name: MethodPaneSelectWord, Summary: "Select a word", Args: PaneSelectWord{}, Result: Selected{}},
	{Name: MethodPaneSelectClear, Summary: "Drop the selection", Args: Target{}},
	{Name: MethodPaneSelection, Summary: "Read the selected text", Args: Target{}, Result: SelectionText{}},
	{Name: MethodPaneCopyMode, Summary: "Take a step in the copy mode of a pane", Args: PaneCopy{}, Result: CopyResult{}},
	{Name: MethodPaneEditScrollback, Summary: "Open the output of a pane in the editor", Args: PaneScrollback{},
		Result: ScrollbackEditing{}},
	{Name: MethodPaneLink, Summary: "Read the link at a cell", Args: PaneCell{}, Result: Link{}},
	{Name: MethodClientFocus, Summary: "Report whether the client's terminal has the focus",
		Args: ClientFocus{}, View: OwnView},
	{Name: MethodClientTheme, Summary: "Report the colors of the client's terminal",
		Args: ClientTheme{}, View: OwnView},
	{Name: MethodPaneInput, Summary: "Send input to the program of a pane", Args: PaneInput{},
		Command: &Command{Path: "pane send", Target: KindPane, IDField: "pane",
			Example: "qcrew pane send w1:p2 'make test' --enter"}},
	{Name: MethodPaneRead, Summary: "Read the text of a pane", Args: PaneRead{}, Result: PaneText{},
		Command: &Command{Path: "pane read", Target: KindPane, IDField: "pane",
			Choices: map[string][]string{"source": {SourceScreen, SourceHistory}},
			Example: "qcrew pane read w1:p2 --source history --lines 100"}},
	{Name: MethodPaneWait, Summary: "Wait for a line of output", Args: PaneWait{}, Result: PaneMatch{},
		Command: &Command{Path: "pane wait", Target: KindPane, IDField: "pane",
			Example: "qcrew pane wait w1:p2 --regex 'PASS|FAIL' --timeout 5m"}},
	{Name: MethodPaneReportAgent, Summary: "Report the session of an agent, for hooks in its pane", Args: PaneReportAgent{},
		Command: &Command{Path: "pane report-agent", Target: KindPane, IDField: "pane",
			Required: []string{"source", "agent_name", "seq"}, Choices: map[string][]string{"state": {AgentWorking, AgentBlocked, AgentIdle}},
			Example: "qcrew pane report-agent --source qcrew:claude --agent-name claude --seq 1 --session-id ID --start startup"}},
	{Name: MethodAgentList, Summary: "List the agents", Result: Agents{},
		Command: &Command{Path: "agent list", Example: "qcrew agent list"}},
	{Name: MethodAgentGet, Summary: "Show an agent", Args: AgentTarget{}, Result: AgentInfo{},
		Command: &Command{Path: "agent get", Target: KindAgent, IDField: "target", Example: "qcrew agent get claude"}},
	{Name: MethodAgentFocus, Summary: "Focus the pane of an agent in the view", Args: AgentTarget{}, Result: AgentInfo{},
		View: AnyView, Command: &Command{Path: "agent focus", Target: KindAgent, IDField: "target",
			Example: "qcrew agent focus w1:p2"}},
	{Name: MethodAgentRead, Summary: "Read the output of an agent", Args: AgentRead{}, Result: PaneText{},
		Command: &Command{Path: "agent read", Target: KindAgent, IDField: "target",
			Choices: map[string][]string{"source": {AgentSourceVisible, AgentSourceRecent,
				AgentSourceRecentUnwrapped, AgentSourceDetection}},
			Example: "qcrew agent read claude --lines 100"}},
	{Name: MethodAgentSendKeys, Summary: "Send key presses to an agent", Args: AgentSendKeys{},
		Command: &Command{Path: "agent send-keys", Target: KindAgent, IDField: "target",
			Example: "qcrew agent send-keys claude esc"}},
	{Name: MethodAgentRename, Summary: "Name an agent", Args: AgentRename{}, Result: AgentInfo{},
		Command: &Command{Path: "agent rename", Target: KindAgent, IDField: "target",
			Example: "qcrew agent rename w1:p2 reviewer"}},
	{Name: MethodAgentStart, Summary: "Start an agent in a pane whose shell waits for a command", Args: AgentStart{},
		Result: AgentInfo{}, Command: &Command{Path: "agent start", Args: []string{"name"},
			Required: []string{"kind", "pane"}, IDFlags: map[string]Kind{"pane": KindPane},
			Example: "qcrew agent start reviewer --kind claude --pane w1:p2 -- --model opus"}},
	{Name: MethodAgentPrompt, Summary: "Give an agent a prompt", Args: AgentPrompt{}, Result: AgentInfo{},
		Command: &Command{Path: "agent prompt", Target: KindAgent, IDField: "target",
			Choices: map[string][]string{"until": {AgentIdle, AgentWorking, AgentBlocked, AgentDone, AgentUnknown}},
			Example: "qcrew agent prompt reviewer 'Review the last commit' --wait --timeout 10m"}},
	{Name: MethodAgentWait, Summary: "Wait until an agent reaches a status", Args: AgentWait{}, Result: AgentInfo{},
		Command: &Command{Path: "agent wait", Target: KindAgent, IDField: "target",
			Choices: map[string][]string{"until": {AgentIdle, AgentWorking, AgentBlocked, AgentDone, AgentUnknown}},
			Example: "qcrew agent wait claude --until blocked --timeout 5m"}},
	{Name: MethodAgentExplain, Summary: "Read what the detection of an agent looks at", Args: AgentTarget{},
		Result: AgentDetection{}},
	{Name: MethodAgentRules, Summary: "List the detection rules in use", Result: AgentRules{},
		Command: &Command{Path: "agent rules", Example: "qcrew agent rules --output json"}},
	{Name: MethodAgentReloadRules, Summary: "Read the detection rule files again", Result: AgentRules{},
		Command: &Command{Path: "agent reload-rules", Example: "qcrew agent reload-rules"}},
	{Name: MethodIntegrationList, Summary: "List the integrations of agents and how they stand", Result: Integrations{},
		Command: &Command{Path: "integration list", Example: "qcrew integration list"}},
	{Name: MethodIntegrationPreview, Summary: "Read which files installing or removing an integration changes",
		Args: IntegrationPlan{}, Result: IntegrationFiles{}},
	{Name: MethodIntegrationInstall, Summary: "Install or update the integration of an agent", Args: IntegrationRef{},
		Result: IntegrationFiles{}, Command: &Command{Path: "integration install", Args: []string{"id"},
			Example: "qcrew integration install claude"}},
	{Name: MethodIntegrationRemove, Summary: "Remove the integration of an agent", Args: IntegrationRef{},
		Result: IntegrationFiles{}, Command: &Command{Path: "integration remove", Args: []string{"id"},
			Example: "qcrew integration remove codex --yes"}},
	{Name: MethodPromptOpen, Summary: "Read the prompt from the input field of an agent", Args: PromptOpen{},
		Result: PromptOpened{}},
	{Name: MethodPromptWrite, Summary: "Replace the prompt in the input field of an agent without sending it",
		Args: PromptWrite{}, Result: PromptWritten{}},
	{Name: MethodPromptInsert, Summary: "Paste text into the input field of an agent without sending it",
		Args: PromptInsert{}},
	{Name: MethodCommandRun, Summary: "Run a shell command in the folder of a pane", Args: CommandRun{},
		Result: CommandStarted{}, View: OwnView},
	{Name: MethodPopupResize, Summary: "Change the size of the popup", Args: PopupSize{}, View: OwnView},
	{Name: MethodPopupClose, Summary: "Close the popup and end its program", Args: Target{}, View: OwnView},
	{Name: MethodNotificationShow, Summary: "Show a notification at the client in the foreground",
		Args: NotificationShow{}, Result: NotificationResult{},
		Command: &Command{Path: "notification show", Args: []string{"title"}, Choices: map[string][]string{
			"position": {NotifyTopLeft, NotifyTopRight, NotifyBottomLeft, NotifyBottomRight},
			"sound":    {SoundNone, SoundDone, SoundRequest}},
			Example: `qcrew notification show "Build failed" --body api --sound request`}},
	{Name: MethodNotificationAnswer, Summary: "Say what became of a notification", Args: NotificationAnswer{},
		View: OwnView},
	{Name: MethodConfigCheck, Summary: "Report what is wrong in the settings file", Result: ConfigReloaded{}},
	{Name: MethodConfigReload, Summary: "Read the settings file again", Result: ConfigReloaded{},
		Command: &Command{Path: "config reload", Example: "qcrew config reload"}},
	{Name: MethodEventsSubscribe, Summary: "Receive the events of the session", Args: EventsSubscribe{},
		Result: Subscribed{}, Command: &Command{Path: "events", Example: "qcrew events --after 120"}},
}
