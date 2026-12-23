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
}

// ReadHook reads the input of the hook of agent. It is false for what must not
// be reported: other events, subagents, other programs that run the same hooks
// and nested runs. lookup is os.LookupEnv of the hook.
func ReadHook(agent string, stdin io.Reader, lookup func(string) (string, bool)) (Hook, bool) {
	data, err := io.ReadAll(io.LimitReader(stdin, maxHookInput+1))
	if err != nil || len(data) > maxHookInput {
		return Hook{}, false
	}
	// Windows PowerShell may put a byte order mark around the input.
	var input map[string]any
	if json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, byteOrderMark))).Decode(&input) != nil {
		return Hook{}, false
	}
	text := func(key string) string {
		s, _ := input[key].(string)
		return s
	}
	h := Hook{SessionID: text("session_id"), Start: text("source")}
	if text("hook_event_name") != hookEvent || h.SessionID == "" {
		return Hook{}, false
	}
	switch agent {
	case "claude":
		_, cursorEnv := lookup("CURSOR_VERSION")
		_, cursor := input["cursor_version"]
		sub := input["agent_id"]
		return h, !cursorEnv && !cursor && (sub == nil || sub == "" || sub == false)
	case "codex":
		inherited, _ := lookup("CODEX_THREAD_ID")
		return h, strings.TrimSpace(text("transcript_path")) != "" && (inherited == "" || inherited == h.SessionID)
	}
	return Hook{}, false
}
