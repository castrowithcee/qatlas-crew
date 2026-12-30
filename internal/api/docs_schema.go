package api

import "maps"

func init() { maps.Copy(fieldDocs, schemaDocs) }

var schemaDocs = map[string]string{
	"proto.Hello.kind":         "hello from the client, welcome from the server",
	"proto.Hello.version":      "protocol version spoken, in the welcome the agreed one",
	"proto.Hello.min_version":  "oldest protocol version accepted",
	"proto.Hello.capabilities": "capabilities offered, in the welcome the agreed ones",
	"proto.Hello.program":      "program version of the sender",
	"proto.Hello.os":           "operating system of the server as in Go's GOOS, only in the welcome",
	"proto.Error.code":         "one of the error codes",
	"proto.Error.message":      "text for people, it may quote what was sent",
	"proto.Error.data":         "more for programs, only where the error code says so",
	"api.Event.space":          "space concerned",
	"api.Event.tab":            "tab concerned",
	"api.Event.stack":          "stack concerned",
	"api.Event.pane":           "pane concerned",
	"api.Event.group":          "worktree group concerned",
	"api.Event.client":         "client concerned",
	"api.Event.code":           "exit status, 128 plus the signal number if a signal ended the program",
	"api.Event.text":           "copied text, label of a failed command or notice, untrusted",
	"api.Event.view":           "what the receiver looks at now, if the event is about that",
	"api.Event.info":           "the pane as it is now, unset if it is gone",
	"api.Event.space_agents":   "most urgent agent status of the space",
	"api.Event.tab_agents":     "most urgent agent status of the tab",
	"api.Event.git":            "git state of the space, unset if it has none",
	"api.Event.folder":         "folder summary of the space, unset if it has none",
	"api.Event.pane_git":       "git state of the focused pane",
	"api.Event.notification":   "notification to show",
	"api.Notification.id":      "id of the notification, for the answer",
}
