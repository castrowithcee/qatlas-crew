package api

import "maps"

func init() { maps.Copy(fieldDocs, promptDocs) }

var promptDocs = map[string]string{
	"api.PromptOpen.pane":         "pane of the agent",
	"api.PromptOpened.text":       "the complete prompt, untrusted",
	"api.PromptOpened.state":      "what the field shows, for writing the prompt back",
	"api.PromptOpened.unsure":     "places where the user may have made a line break that the text lacks",
	"api.PromptOpened.insert":     "the field cannot be read, prompt.insert takes the new text",
	"api.PromptSend.pane":         "pane of the agent",
	"api.PromptSend.state":        "state from opening the prompt to replace the field, else the text is pasted",
	"api.PromptSend.text":         "the prompt to send",
	"api.PromptDrafts.client":     "name of the client, the same after a new connection",
	"api.PromptDrafts.before":     "names of clients whose text this one has taken over",
	"api.PromptDrafts.panes":      "all panes for which the client holds text in an editor of its own",
	"api.PromptInsert.pane":       "pane of the agent",
	"api.PromptInsert.text":       "text to paste at the cursor",
	"api.PromptWrite.pane":        "pane of the agent",
	"api.PromptWrite.state":       "state from opening the prompt",
	"api.PromptWrite.text":        "the new prompt",
	"api.PromptWritten.unchanged": "the text is as it was opened, nothing was sent",
}
