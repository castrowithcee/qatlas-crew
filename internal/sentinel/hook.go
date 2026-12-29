package sentinel

import (
	"bufio"
	"bytes"
	"context"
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

// RunHook runs "qcrew sentinel-hook AGENT": it reads the input of the hook of an agent from stdin and writes its
// answer to stdout, nothing to allow the call. Outside of Crew and with Sentinel off it allows without doing
// anything. Once on, every failure denies. It always returns 0, the answer carries the denial.
func RunHook(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if os.Getenv("QCREW_PANE_ID") == "" || os.Getenv("QCREW_SESSION") == "" {
		return 0
	}
	// Grok also runs the hooks of Claude Code and Cursor, with an input of its own. Its own entry checks the call.
	if os.Getenv("GROK_HOOK_EVENT") != "" && len(args) == 1 && (args[0] == "claude" || args[0] == "cursor") {
		return 0
	}
	answer, err := decide(args, stdin)
	if err != nil {
		answer = denial(args, err)
	}
	if _, err := stdout.Write(answer); err != nil {
		fmt.Fprintln(stderr, "qcrew: Sentinel could not answer:", err)
		return 2 // the other way an agent understands a denial
	}
	return 0
}

// denial is the answer of Crew when the check itself cannot run.
func denial(args []string, cause error) []byte {
	deny := claudeDeny
	if len(args) == 1 && hosts[args[0]].deny != nil {
		deny = hosts[args[0]].deny
	}
	return deny("Qatlas Crew Sentinel blocked this call because it could not check it: " + cause.Error() +
		". Tell the user, who can turn Sentinel off in Settings, Sentinel, or with 'qcrew sentinel off'.")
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
	var h host
	if len(args) == 1 {
		h = hosts[args[0]]
	}
	if h.flag == "" {
		return nil, fmt.Errorf("the hook names no known agent: %q", args)
	}
	return check(l, h, unmarked(stdin))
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
func check(l store.Layout, h host, stdin io.Reader) ([]byte, error) {
	dir, err := ownDir(l)
	if err != nil {
		return nil, err
	}
	program, err := install(dir)
	if err != nil {
		return nil, err
	}
	if s, err := readSaved(dir); err == nil {
		syncTests(dir, s.hint()) // an update of Crew may bring other commands
	}
	ctx, cancel := context.WithTimeout(context.Background(), hookDeadline)
	defer cancel()
	return tryNodes(ctx, h, dir, lookNode(l), stdin, checkEnv(dir), filepath.Join(program, gateFile), "hook", h.flag)
}

// checkEnv keeps the rules, settings and logs of cc-safety-net below home.
func checkEnv(home string) []string {
	return nodeEnv(
		"CC_SAFETY_NET_HOME="+home,
		"CC_SAFETY_NET_AUDIT_HOME="+home,
		"CC_SAFETY_NET_PROJECT_TIGHTEN_ONLY=1",
		"CC_SAFETY_NET_BLOCK_ON_HOOK_FAILURE=1",
		"CC_SAFETY_NET_NO_UPDATE_CHECK=1",
	)
}

// tryNodes runs the check with the first Node that can. One in front that could not is remembered and left out from
// then on, so that not every call starts twice. It never downloads.
func tryNodes(ctx context.Context, h host, dir string, nodes []string, stdin io.Reader, env []string,
	args ...string,
) ([]byte, error) {
	var input []byte
	if len(nodes) > 1 {
		var err error
		if input, err = io.ReadAll(stdin); err != nil {
			return nil, err
		}
		if skipped(dir, nodes[0]) {
			nodes = nodes[1:]
		}
	}
	var failed error
	for i, node := range nodes {
		if input != nil {
			stdin = bytes.NewReader(input)
		}
		out, errOut, err := runTree(ctx, node, stdin, env, args...)
		var exit *exec.ExitError
		switch {
		case ctx.Err() != nil:
			return nil, fmt.Errorf("the check did not answer within %s", hookDeadline)
		case err == nil || h.denies(err, out):
			if i > 0 {
				skip(dir, nodes[0])
			}
			return understood(h, out, errOut)
		case errors.As(err, &exit) && exit.ExitCode() == exitTooOld:
			err = fmt.Errorf("%w: %s is %s", ErrNodeTooOld, node, bytes.TrimSpace(errOut))
		default:
			err = fmt.Errorf("the check failed: %s", cause(err, errOut))
		}
		if failed == nil {
			failed = err
		}
	}
	if failed == nil {
		failed = ErrNodeMissing
	}
	return nil, failed
}

// skippedFile names the Node that was left out last, as it was then.
const skippedFile = "skipped-node"

func nodeMark(path string) []byte {
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	return fmt.Appendf(nil, "%s\n%d\n%d\n", path, info.Size(), info.ModTime().UnixNano())
}

func skipped(dir, node string) bool {
	b, err := os.ReadFile(filepath.Join(dir, skippedFile))
	return err == nil && len(b) > 0 && bytes.Equal(b, nodeMark(node))
}

// skip is best effort: without the mark the next call only tries the Node again.
func skip(dir, node string) {
	if mark := nodeMark(node); mark != nil {
		_ = writeFile(filepath.Join(dir, skippedFile), mark)
	}
}

// denies reports whether the check ended as it does for this agent after a denial.
func (h host) denies(err error, out []byte) bool {
	var exit *exec.ExitError
	return h.denyExit != 0 && errors.As(err, &exit) && exit.ExitCode() == h.denyExit && h.acts(out)
}

// understood passes on what cc-safety-net answers: nothing to allow, else a decision the agent acts on.
func understood(h host, out, errOut []byte) ([]byte, error) {
	if len(bytes.TrimSpace(out)) == 0 {
		if bytes.Contains(errOut, []byte("CC Safety Net error:")) {
			return nil, errors.New("the check reported an error and gave no answer")
		}
		return nil, nil
	}
	if h.passes != nil && h.passes(out) {
		return nil, nil
	}
	if !h.acts(out) {
		return nil, errors.New("the check gave an answer that is not understood")
	}
	return out, nil
}
