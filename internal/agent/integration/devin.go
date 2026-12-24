package integration

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// DevinListTimeout bounds the look into the sessions of Devin, which a report
// of its hook may need.
const DevinListTimeout = 2 * time.Second

// devinList returns the sessions Devin lists for the folder dir.
var devinList = func(dir string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), DevinListTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "devin", "list", "--format", "json")
	cmd.Dir, cmd.WaitDelay = dir, 100*time.Millisecond
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(io.LimitReader(out, maxHookInput))
	if err := cmd.Wait(); err != nil {
		return nil, err
	}
	return data, readErr
}

// readDevin asks Devin for the session of the project if the hook names none.
// A prompt and a start anew are too early for that: the newest session listed
// is still another one.
func readDevin(in hookInput, lookup func(string) (string, bool)) (Hook, bool) {
	h := Hook{SessionID: in.text("session_id", "sessionId")}
	event := in.text("hook_event_name")
	if h.SessionID == "" && event != "UserPromptSubmit" &&
		(event != sessionStart || in.text("source") != "startup") {
		dir, _ := lookup("DEVIN_PROJECT_DIR")
		h.SessionID = devinSession(dir)
	}
	return h, true
}

func devinSession(dir string) string {
	if dir == "" {
		var err error
		if dir, err = os.Getwd(); err != nil {
			return ""
		}
	}
	data, err := devinList(dir)
	var sessions []any
	if err != nil || json.Unmarshal(data, &sessions) != nil {
		return ""
	}
	for _, s := range sessions {
		entry, _ := s.(map[string]any)
		in := hookInput(entry)
		id, folder := in.text("id"), in.text("working_directory")
		if id != "" && folder != "" && sameFolder(dir, folder) {
			return id
		}
	}
	return ""
}

func sameFolder(a, b string) bool {
	resolve := func(path string) string {
		if real, err := filepath.EvalSymlinks(path); err == nil {
			return real
		}
		return filepath.Clean(path)
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(resolve(a), resolve(b))
	}
	return resolve(a) == resolve(b)
}
