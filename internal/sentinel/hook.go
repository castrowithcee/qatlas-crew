package sentinel

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// hookDeadline bounds one call of the hook, below HookTimeout. It is replaced in tests.
var hookDeadline = 20 * time.Second

// hostFlags are the agents that RunHook knows, with the flag cc-safety-net takes for each.
var hostFlags = map[string]string{"claude": "--claude-code"}

// RunHook runs "qcrew sentinel-hook AGENT": it reads the input of the hook of an agent from stdin and writes its
// answer to stdout, nothing to allow the call. Outside of Crew and with Sentinel off it allows without doing
// anything. Once on, every failure denies. It always returns 0, the answer carries the denial.
func RunHook(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if os.Getenv("QCREW_PANE_ID") == "" || os.Getenv("QCREW_SESSION") == "" {
		return 0
	}
	answer, err := decide(args, stdin)
	if err != nil {
		answer = denial(err)
	}
	if _, err := stdout.Write(answer); err != nil {
		fmt.Fprintln(stderr, "qcrew: Sentinel could not answer:", err)
		return 2 // the other way an agent understands a denial
	}
	return 0
}

// denial is the answer of Crew when the check itself cannot run.
func denial(cause error) []byte {
	b, _ := json.Marshal(map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName":      "PreToolUse",
		"permissionDecision": "deny",
		"permissionDecisionReason": "Qatlas Crew Sentinel blocked this call because it could not check it: " +
			cause.Error() + ". Tell the user, who can turn Sentinel off in Settings, Sentinel, " +
			"or with 'qcrew sentinel off'.",
	}}) // strings only
	return append(b, '\n')
}

func decide(args []string, stdin io.Reader) ([]byte, error) {
	l, err := store.Home()
	if err != nil {
		return nil, err
	}
	on, err := Enabled(l)
	if err != nil {
		return nil, fmt.Errorf("its switch cannot be read: %w", err)
	}
	if !on {
		return nil, nil
	}
	if len(args) != 1 || hostFlags[args[0]] == "" {
		return nil, fmt.Errorf("the hook names no known agent: %q", args)
	}
	return check(l, hostFlags[args[0]], unmarked(stdin))
}

// unmarked drops a byte order mark, which PowerShell may put in front of what it passes on.
func unmarked(r io.Reader) io.Reader {
	br := bufio.NewReader(r)
	if b, _ := br.Peek(3); string(b) == "\ufeff" {
		_, _ = br.Discard(3)
	}
	return br
}

// check lets cc-safety-net decide. Its rules, settings and logs stay in the folder of Sentinel.
func check(l store.Layout, flag string, stdin io.Reader) ([]byte, error) {
	dir, err := ownDir(l)
	if err != nil {
		return nil, err
	}
	program, err := install(dir)
	if err != nil {
		return nil, err
	}
	node, err := lookNode()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), hookDeadline)
	defer cancel()
	env := nodeEnv(
		"CC_SAFETY_NET_HOME="+dir,
		"CC_SAFETY_NET_AUDIT_HOME="+dir,
		"CC_SAFETY_NET_PROJECT_TIGHTEN_ONLY=1",
		"CC_SAFETY_NET_BLOCK_ON_HOOK_FAILURE=1",
		"CC_SAFETY_NET_NO_UPDATE_CHECK=1",
	)
	out, errOut, err := runTree(ctx, node, stdin, env, filepath.Join(program, gateFile), "hook", flag)
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return nil, fmt.Errorf("the check did not answer within %s", hookDeadline)
	case errors.As(err, &exit) && exit.ExitCode() == exitTooOld:
		return nil, fmt.Errorf("%w: %s is %s", ErrNodeTooOld, node, bytes.TrimSpace(errOut))
	case err != nil:
		return nil, fmt.Errorf("the check failed: %s", cause(err, errOut))
	}
	return understood(out, errOut)
}

// understood passes on what cc-safety-net answers: nothing to allow, else a decision that denies or asks.
func understood(out, errOut []byte) ([]byte, error) {
	if len(bytes.TrimSpace(out)) == 0 {
		if bytes.Contains(errOut, []byte("CC Safety Net error:")) {
			return nil, errors.New("the check reported an error and gave no answer")
		}
		return nil, nil
	}
	var answer struct {
		Output struct {
			Decision string `json:"permissionDecision"`
		} `json:"hookSpecificOutput"`
	}
	if json.Unmarshal(out, &answer) != nil || answer.Output.Decision != "deny" && answer.Output.Decision != "ask" {
		return nil, errors.New("the check gave an answer that is not understood")
	}
	return out, nil
}
