package integration

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
)

// maxHookInput bounds what a hook passes.
const maxHookInput = 1 << 20

// Hook is what the hook of an agent says about a session. It has no path: one
// from WSL is not absolute on Windows, and the id is enough.
type Hook struct {
	SessionID string
	Start     string // why the session started
	State     string // "working", "blocked" or "idle", "" for a session only
}

// actionAgents tell in their hook entries what happened, the input only names
// the session.
var actionAgents = map[string]bool{"kimi": true, "mastracode": true}

// ReadHook reads the input of the hook of agent, with action the argument of
// its entry, if it has one. It is false for what must not be reported: other
// events, subagents, other programs that run the same hooks and nested runs.
// lookup is os.LookupEnv of the hook.
func ReadHook(agent, action string, stdin io.Reader, lookup func(string) (string, bool)) (Hook, bool) {
	read := hookReaders[agent]
	if actionAgents[agent] {
		read = readAction(action)
	}
	if read == nil {
		return Hook{}, false
	}
	data, err := io.ReadAll(io.LimitReader(stdin, maxHookInput+1))
	switch {
	case err != nil:
		return Hook{}, false
	case len(data) <= maxHookInput:
	case actionAgents[agent]:
		// The state counts without the input of a large tool call. Read it
		// all, so that the agent can write it.
		_, _ = io.Copy(io.Discard, stdin)
		data = nil
	default:
		return Hook{}, false
	}
	// Windows PowerShell may put a byte order mark around the input.
	data = bytes.TrimPrefix(data, byteOrderMark)
	if at := bytes.IndexByte(data, '{'); agent == "cursor" && at > 0 {
		data = data[at:] // Cursor on Windows may put more in front
	}
	// Input that cannot be read is left empty: Grok and Devin can do without.
	input := hookInput{}
	if json.NewDecoder(bytes.NewReader(data)).Decode(&input) != nil {
		input = hookInput{}
	}
	h, ok := read(input, lookup)
	if !ok || h.SessionID == "" && h.State == "" {
		return Hook{}, false
	}
	return h, true
}

type hookInput map[string]any

// text returns the first of keys that holds a text.
func (in hookInput) text(keys ...string) string {
	for _, key := range keys {
		if s, _ := in[key].(string); s != "" {
			return s
		}
	}
	return ""
}

type hookReader func(in hookInput, lookup func(string) (string, bool)) (Hook, bool)

var hookReaders = map[string]hookReader{
	"claude":   readClaude,
	"codex":    readCodex,
	"copilot":  readCopilot,
	"devin":    readDevin,
	"droid":    readSessionID,
	"qodercli": readSessionID,
	"qwen":     readQwen,
	"cursor":   readCursor,
	"agy":      readAgy,
	"grok":     readGrok,
	"letta":    readLetta,
}

// readAction reads the hooks of Kimi Code and MastraCode.
func readAction(action string) hookReader {
	return func(in hookInput, _ func(string) (string, bool)) (Hook, bool) {
		h := Hook{SessionID: in.text("session_id")}
		switch action {
		case "session":
			h.Start = "startup"
			return h, true
		case "working", "blocked", "idle":
			h.State = action
			return h, true
		}
		return h, false
	}
}

func readClaude(in hookInput, lookup func(string) (string, bool)) (Hook, bool) {
	_, cursorEnv := lookup("CURSOR_VERSION")
	_, cursor := in["cursor_version"]
	sub := in["agent_id"]
	return Hook{SessionID: in.text("session_id"), Start: in.text("source")},
		in.text("hook_event_name") == sessionStart && !cursorEnv && !cursor &&
			(sub == nil || sub == "" || sub == false)
}

func readCodex(in hookInput, lookup func(string) (string, bool)) (Hook, bool) {
	h := Hook{SessionID: in.text("session_id"), Start: in.text("source")}
	inherited, _ := lookup("CODEX_THREAD_ID")
	return h, in.text("hook_event_name") == sessionStart && strings.TrimSpace(in.text("transcript_path")) != "" &&
		(inherited == "" || inherited == h.SessionID)
}

// readCopilot takes input without an event name for a session start unless it
// looks like that of another event.
func readCopilot(in hookInput, _ func(string) (string, bool)) (Hook, bool) {
	h := Hook{SessionID: in.text("session_id", "sessionId")}
	if event := in.text("hook_event_name", "hookEventName"); event != "" {
		return h, strings.EqualFold(strings.NewReplacer("_", "", "-", "").Replace(event), sessionStart)
	}
	_, prompt := in["prompt"]
	return h, !prompt && in.text("tool_name", "toolName", "notification_type", "notificationType",
		"stop_reason", "stopReason", "reason") == ""
}

func readSessionID(in hookInput, _ func(string) (string, bool)) (Hook, bool) {
	return Hook{SessionID: in.text("session_id")}, true
}

func readQwen(in hookInput, _ func(string) (string, bool)) (Hook, bool) {
	h := Hook{SessionID: in.text("session_id")}
	switch source := in.text("source"); source {
	case "startup", "resume", "clear", "compact", "branch":
		h.Start = source
	}
	return h, true
}

func readCursor(in hookInput, _ func(string) (string, bool)) (Hook, bool) {
	event := in.text("hook_event_name", "hookEventName")
	return Hook{SessionID: in.text("session_id", "sessionId", "conversation_id", "conversationId")},
		event == "" || event == "sessionStart"
}

func readAgy(in hookInput, _ func(string) (string, bool)) (Hook, bool) {
	return Hook{SessionID: in.text("conversationId")}, true
}

func readGrok(in hookInput, lookup func(string) (string, bool)) (Hook, bool) {
	h := Hook{Start: in.text("source")}
	if h.SessionID, _ = lookup("GROK_SESSION_ID"); h.SessionID == "" {
		h.SessionID = in.text("session_id", "sessionId")
	}
	switch in.text("hook_event_name", "hookEventName") {
	case "", "session_start", sessionStart, "sessionStart":
		return h, true
	}
	return h, false
}

// readLetta names the default conversation after its agent, as every agent has
// one.
func readLetta(in hookInput, _ func(string) (string, bool)) (Hook, bool) {
	h := Hook{SessionID: in.text("conversation_id"), Start: "resume"}
	if in["is_new_session"] == true {
		h.Start = "new"
	}
	if h.SessionID != "default" {
		return h, true
	}
	agent := in.text("agent_id")
	h.SessionID = "default:" + agent
	return h, agent != ""
}
