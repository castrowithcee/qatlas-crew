package sentinel

import (
	"bytes"
	"context"
	"io"
	"os/exec"
	"strings"
	"time"
)

const (
	// maxOutput bounds what is kept of each stream; a longer answer is cut and therefore not understood.
	maxOutput = 4 << 20
	// pipeDelay is how long a process that outlives Node may keep its pipes open.
	pipeDelay = time.Second
)

type capped struct{ bytes.Buffer }

func (c *capped) Write(p []byte) (int, error) {
	c.Buffer.Write(p[:min(len(p), max(0, maxOutput-c.Len()))])
	return len(p), nil
}

// runTree runs a program without a window and ends it together with its children when ctx ends.
func runTree(ctx context.Context, path string, stdin io.Reader, env []string, args ...string) (out, errOut []byte, err error) {
	cmd := exec.CommandContext(ctx, path, args...)
	var o, e capped
	cmd.Stdin, cmd.Stdout, cmd.Stderr, cmd.Env = stdin, &o, &e, env
	cmd.WaitDelay = pipeDelay
	tree := prepare(cmd)
	defer tree.close()
	if err = cmd.Start(); err == nil {
		tree.started(cmd)
		err = cmd.Wait()
	}
	return o.Bytes(), e.Bytes(), err
}

// cause says in one line why a program failed.
func cause(err error, errOut []byte) string {
	line, _, _ := strings.Cut(strings.TrimSpace(string(errOut)), "\n")
	if line == "" {
		return err.Error()
	}
	return err.Error() + ": " + line[:min(len(line), 200)]
}
