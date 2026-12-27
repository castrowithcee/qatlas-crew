package api

import "maps"

func init() { maps.Copy(fieldDocs, queryDocs) }

var queryDocs = map[string]string{
	"api.PaneZoom.id":     "pane whose stack shows alone",
	"api.PaneZoom.mode":   "toggle (default), on or off",
	"api.PaneRead.colors": "keep the escape sequences for colors and styles",

	"api.Neighbor.pane": "the pane of the active tab on that side, that tab itself if it has no terminal, empty at an edge",
	"api.Edges.left":    "the stack of the pane reaches the left edge of its space",
	"api.Edges.right":   "the stack reaches the right edge",
	"api.Edges.up":      "the stack reaches the upper edge",
	"api.Edges.down":    "the stack reaches the lower edge",

	"api.Processes.foreground": "programs in the foreground, parents first",
	"api.Processes.background": "the other programs of the pane",
	"api.Process.pid":          "process ID, missing if unknown",
	"api.Process.name":         "name of the program, untrusted",
	"api.Process.args":         "arguments with the program, untrusted",
	"api.Process.own":          "the program the pane was started with",

	"api.EventsWait.event":        "kind of event, such as pane.exited",
	"api.EventsWait.space":        "only events of this space",
	"api.EventsWait.tab":          "only events of this tab",
	"api.EventsWait.pane":         "only events of this pane",
	"api.EventsWait.agent_status": "with pane.updated: blocked, done, working, idle or unknown",
	"api.EventsWait.after":        "also events with a higher number than this",
	"api.EventsWait.timeout_ms":   "give up after this many milliseconds, 0 for never",
	"api.EventMatch.seq":          "number of the event",
	"api.EventMatch.event":        "kind of the event, state.reset if events were lost",
	"api.EventMatch.data":         "what the event is about",

	"api.Event.space":        "space concerned",
	"api.Event.tab":          "tab concerned",
	"api.Event.stack":        "stack concerned",
	"api.Event.pane":         "pane concerned",
	"api.Event.group":        "worktree group concerned",
	"api.Event.client":       "client concerned",
	"api.Event.code":         "exit status of pane.exited",
	"api.Event.text":         "text of the event, untrusted",
	"api.Event.view":         "what the receiver looks at now",
	"api.Event.info":         "the pane as it is now",
	"api.Event.space_agents": "most urgent agent status in the space",
	"api.Event.tab_agents":   "most urgent agent status in the tab",
	"api.Event.git":          "git state of the space",
	"api.Event.folder":       "git state of the repositories in the folder of the space",
	"api.Event.pane_git":     "git state of the focused pane",
	"api.Event.notification": "the notification to show",
}
