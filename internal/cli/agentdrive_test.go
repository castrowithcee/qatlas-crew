package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// playAgent is an agent that reports its status and works on every line of
// input. "ask" ends in a question.
func playAgent(tracker string) error {
	conn, err := proto.Dial(tracker)
	if err != nil {
		return err
	}
	defer conn.Close()
	time.AfterFunc(lifetime, func() { os.Exit(1) })
	if err := json.NewEncoder(conn).Encode(report{}); err != nil {
		return err
	}
	status := func(s string) { fmt.Printf("\x1b]7501;state=%s:app=claude-code\x1b\\", s) }
	status("idle")
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		status("working")
		fmt.Println("worked on: " + in.Text())
		if in.Text() == "ask" {
			status("blocked")
		} else {
			status("idle")
		}
	}
	return nil
}

func TestAgentDriveUsage(t *testing.T) {
	emptyHome(t)
	for _, args := range [][]string{
		{"rename", "claude"}, {"rename", "claude", "one", "--clear"}, {"rename", "claude", ""},
		{"start", "one", "--kind", "claude"}, {"start", "one", "--pane", "w1:p1"},
		{"start", "one", "two", "--kind", "claude", "--pane", "w1:p1"}, {"start", "--kind", "claude", "--pane", "w1:p1", "--", "x"},
		{"start", "one", "--kind", "claude", "--pane", "w1:p1", "--timeout", "0"},
		{"prompt"}, {"prompt", "claude"}, {"prompt", "claude", ""}, {"prompt", "claude", "go", "--until", "idle"},
		{"prompt", "claude", "go", "--timeout", "5s"}, {"prompt", "claude", "go", "--wait", "--until", "ready"},
	} {
		ctl(t, "", 2, append([]string{"agent"}, args...)...)
	}
	wantValues(t, []string{"agent", "start", "one", "--kind", ""}, "claude", "codex", "omp")
	wantValues(t, []string{"agent", "prompt", "one", "--until", ""}, "idle", "done")
	program, _ := ctl(t, "", 0, "__complete", "agent", "start", "one", "--", "")
	if program != ":0\n" {
		t.Errorf("the shell does not complete arguments of the agent: %q", program)
	}
}
