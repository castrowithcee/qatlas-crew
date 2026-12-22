package api

// fieldDocs describes every field of the arguments and results of Methods,
// keyed by type and JSON name.
var fieldDocs = map[string]string{
	"api.Size.cols": "width in character cells",
	"api.Size.rows": "height in character cells",

	"api.ConfigReloaded.problems": "what is wrong in the settings file, with the line, untrusted",

	"api.Target.id": "space, tab or pane to act on",

	"api.Launch.command": "program and arguments, the default shell if empty",
	"api.Launch.dir":     "absolute working directory",
	"api.Launch.env":     "KEY=value entry added to the environment",

	"api.SpaceCreate.name":  "name of the space",
	"api.SpaceCreate.focus": "show the new pane in the view",

	"api.TabCreate.space": "space that gets the tab",
	"api.TabCreate.name":  "name of the tab",
	"api.TabCreate.focus": "show the new pane in the view",

	"api.PaneSplit.pane":      "pane to split",
	"api.PaneSplit.direction": "side of the new pane: left, right, up or down",
	"api.PaneSplit.ratio":     "share of the new pane, 0 for half",
	"api.PaneSplit.focus":     "show the new pane in the view",

	"api.Created.space": "space of the new pane",
	"api.Created.tab":   "tab of the new pane",
	"api.Created.pane":  "the new pane",

	"api.PaneInput.pane": "pane that gets the input",
	"api.PaneInput.data": "bytes to send, base64",

	"api.PaneRead.pane":   "pane to read",
	"api.PaneRead.source": "screen (default) or history, which adds the scrollback",
	"api.PaneRead.lines":  "only the last so many lines, 0 for all",
	"api.PaneRead.unwrap": "join lines the terminal wrapped",

	"api.PaneText.text":      "plain text from the program, untrusted",
	"api.PaneText.truncated": "the beginning was cut",
	"api.PaneText.position":  "where the output stands, for waiting after it",

	"api.PaneWait.pane":       "pane to watch",
	"api.PaneWait.text":       "wait for a line that contains this text",
	"api.PaneWait.regex":      "wait for a line that matches this RE2 expression",
	"api.PaneWait.after":      "search only output after this position",
	"api.PaneWait.timeout_ms": "give up after this many milliseconds, 0 for never",

	"api.PaneMatch.matched":  "a line was found",
	"api.PaneMatch.line":     "the line, untrusted",
	"api.PaneMatch.position": "where to go on searching",
	"api.PaneMatch.lost":     "output was dropped before it could be searched",

	"api.EventsSubscribe.after": "send events with a higher number, new ones only if unset",
	"api.Subscribed.seq":        "events with a higher number follow",

	"api.State.seq":          "number of the last event this includes",
	"api.State.spaces":       "spaces in their order",
	"api.State.panes":        "what is known about each pane",
	"api.State.view":         "what the calling client looks at, only if attached",
	"api.State.agent_status": "most urgent agent status of each space and tab",
	"api.State.git":          "repository of each space whose directory is in one",
	"api.State.notice":       "trouble with the saved session",

	"api.View.client": "the calling client",
	"api.View.space":  "space in view",
	"api.View.tab":    "tab in view",
	"api.View.pane":   "focused pane",

	"api.Pane.id":           "pane",
	"api.Pane.status":       "starting, running or failed",
	"api.Pane.title":        "title set by the program, untrusted",
	"api.Pane.dir":          "working directory, untrusted",
	"api.Pane.error":        "why the program did not start, untrusted",
	"api.Pane.agent":        "agent in the pane",
	"api.Pane.agent_status": "blocked, done, working, idle or unknown",
	"api.Pane.program":      "program in the foreground, untrusted",

	"api.Git.branch":   "branch, or the short commit without one, untrusted",
	"api.Git.detached": "no branch is checked out",
	"api.Git.ahead":    "commits only the branch has",
	"api.Git.behind":   "commits only its upstream has",

	"api.DirList.path":   "absolute folder to list, the home folder if empty, / for the drives on Windows",
	"api.Dirs.path":      "the folder that was listed",
	"api.Dirs.parent":    "the folder above, empty at the top",
	"api.Dirs.repo":      "the folder is the root of a git working tree",
	"api.Dirs.dirs":      "folders by name",
	"api.Dirs.truncated": "there are more folders than listed",
	"api.Dir.name":       "name of the folder, untrusted",
	"api.Dir.path":       "absolute path of the folder",
	"api.Dir.repo":       "the folder is the root of a git working tree",

	"api.FilesAt.space": "space whose folder is the root, not needed with root",
	"api.FilesAt.root":  "another absolute folder as the root, to leave that of the space on purpose",
	"api.FilesAt.path":  "path below the root with / between names, empty for the root",

	"api.FilesList.offset":   "number of entries to leave out, the next of the part before",
	"api.FilesList.revision": "revision last seen, to learn only that nothing changed",
	"api.FileList.root":      "the root that was used",
	"api.FileList.revision":  "changes with the entries of the folder",
	"api.FileList.unchanged": "the folder is as at the revision given, no entries follow",
	"api.FileList.entries":   "folders first, then by name",
	"api.FileList.total":     "number of entries in all parts",
	"api.FileList.next":      "offset of the next part, 0 after the last",
	"api.FileList.truncated": "the folder holds more than is listed",
	"api.FileEntry.name":     "name of the entry, untrusted",
	"api.FileEntry.kind":     "file, dir, link or other",
	"api.FileEntry.size":     "bytes of a file",
	"api.FileEntry.modified": "last change, Unix time in milliseconds",
	"api.FileEntry.hidden":   "starts with a dot or is hidden by the system",
	"api.FileEntry.target":   "where a link points, untrusted",
	"api.FileEntry.open_dir": "a link to a folder below the root, which can be listed",
	"api.FileEntry.broken":   "the name is not valid UTF-8 and cannot be used in a path",

	"api.FilesRead.revision":    "revision last seen, to learn only that nothing changed",
	"api.FileContent.root":      "the root that was used",
	"api.FileContent.revision":  "changes with the content",
	"api.FileContent.unchanged": "the file is as at the revision given",
	"api.FileContent.status":    "text, binary or too_large",
	"api.FileContent.text":      "content as UTF-8, untrusted",
	"api.FileContent.encoding":  "utf-8, utf-8-bom, utf-16le or utf-16be",
	"api.FileContent.size":      "bytes of the file",
	"api.FileContent.modified":  "last change, Unix time in milliseconds",

	"api.FilesSearch.query":   "text to find, without case unless it has a capital letter",
	"api.FilesSearch.ignored": "also search what git ignores",
	"api.FileMatches.root":    "the root that was used",
	"api.FileMatches.matches": "findings, near folders first",
	"api.FileMatches.end":     "why the search stopped early: entries, time, matches or canceled",
	"api.FileMatches.limit":   "the limit that was reached, in entries, seconds or matches",
	"api.FileMatch.path":      "path below the root, untrusted",
	"api.FileMatch.kind":      "file, dir, link or other",
	"api.FileMatch.hidden":    "the entry or a folder above it is hidden",
	"api.FileMatch.line":      "line from 1, for a finding in a content",
	"api.FileMatch.text":      "the line, shortened, untrusted",

	"api.FilesMarks.revision": "revision last seen, to learn only that nothing changed",
	"api.FileMarks.root":      "the root that was used",
	"api.FileMarks.revision":  "changes with the marks",
	"api.FileMarks.unchanged": "the marks are as at the revision given",
	"api.FileMarks.marks":     "ignored, staged, new, modified or conflict by entry name",
	"api.FileMarks.ignored":   "git ignores the folder itself",
	"api.FileMarks.truncated": "there are more marks than listed",

	"state.Space.id":     "space",
	"state.Space.name":   "name of the space",
	"state.Space.host":   "machine of the space, empty for this one",
	"state.Space.tabs":   "tabs in their order",
	"state.Space.groups": "tab groups",

	"state.Group.id":     "group",
	"state.Group.name":   "name of the group",
	"state.Group.path":   "directory of the group",
	"state.Group.branch": "branch of the group",

	"state.Tab.id":     "tab",
	"state.Tab.name":   "name of the tab",
	"state.Tab.group":  "group of the tab",
	"state.Tab.root":   "layout of the panes",
	"state.Tab.zoomed": "pane that fills the tab",
	"state.Tab.cols":   "width in character cells",
	"state.Tab.rows":   "height in character cells",

	"state.Node.pane":   "pane of a leaf",
	"state.Node.axis":   "how a split divides: side by side or stacked",
	"state.Node.ratio":  "share of the first part",
	"state.Node.first":  "left or upper part",
	"state.Node.second": "right or lower part",

	"api.PaneKey.pane": "pane that gets the keys",
	"api.PaneKey.key":  "the key",
	"api.PaneKey.more": "keys that follow it as part of the same input",

	"api.Key.code":       "number of a named key, 0 for a character",
	"api.Key.rune":       "code point of the character",
	"api.Key.mods":       "modifier bits: shift 1, ctrl 2, alt 4, super 8, hyper 16, meta 32",
	"api.Key.action":     "0 press, 1 repeat, 2 release",
	"api.Key.repeat":     "grouped presses, 0 counts as 1",
	"api.Key.text":       "what the key typed on the user's layout",
	"api.Key.shifted":    "character with Shift",
	"api.Key.composing":  "a dead key",
	"api.Key.win32":      "record of a Windows console",
	"api.Key.from_bytes": "read from terminal input bytes",

	"api.Win32Key.virtual_key":   "virtual key code",
	"api.Win32Key.scan_code":     "scan code",
	"api.Win32Key.unicode":       "UTF-16 code unit",
	"api.Win32Key.control_state": "state of the control keys",

	"api.PaneMouse.pane":   "pane under the mouse",
	"api.PaneMouse.action": "0 press, 1 release, 2 motion",
	"api.PaneMouse.button": "0 none, 1 left, 2 middle, 3 right, 4 to 7 wheel up, down, left, right",
	"api.PaneMouse.mods":   "modifier bits",
	"api.PaneMouse.col":    "column from 0",
	"api.PaneMouse.row":    "row from 0",

	"api.MouseResult.route": "program, scrolled or client",

	"api.PanePaste.pane": "pane to paste into",
	"api.PanePaste.text": "text to paste",

	"api.ClientFocus.focused": "the client's terminal has the keyboard focus",

	"api.PaneScroll.pane":     "pane to scroll",
	"api.PaneScroll.lines":    "rows, positive towards older output",
	"api.PaneScrollTo.pane":   "pane to scroll",
	"api.PaneScrollTo.offset": "rows above the end of the output",

	"api.PaneCell.pane": "pane",
	"api.PaneCell.col":  "column from 0",
	"api.PaneCell.row":  "row from 0",

	"api.PaneSelectBegin.lines": "select whole rows",
	"api.Selected.active":       "the pane has a visible selection",
	"api.SelectionText.text":    "selected text, untrusted",
	"api.Link.url":              "address at the cell, untrusted",

	"api.PaneRatio.pane":  "pane whose border moves",
	"api.PaneRatio.side":  "side of the border: left, right, up or down",
	"api.PaneRatio.ratio": "share of the left or upper part, 0 to 1",

	"api.PaneSwap.pane":      "pane to swap",
	"api.PaneSwap.with":      "pane of the same tab to swap with",
	"api.PaneSwap.direction": "swap with the neighbor on this side",

	"api.PaneDirection.pane":      "pane to start from",
	"api.PaneDirection.direction": "side: left, right, up or down",

	"api.Rename.id":   "space, tab or pane to name",
	"api.Rename.name": "new name",

	"api.TabMove.id":    "tab to move",
	"api.TabMove.space": "space it goes to",
	"api.TabMove.index": "position in the space, from 0",

	"api.SpaceMove.id":    "space to move",
	"api.SpaceMove.index": "position in the list, from 0",

	"state.Pane.id":   "pane",
	"state.Pane.name": "name of the pane",
}
