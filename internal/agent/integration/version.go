package integration

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"time"
)

const versionTimeout = 5 * time.Second

var versionPattern = regexp.MustCompile(`(?:^|\s)v?(\d+)\.(\d+)(?:\.(\d+))?`)

func versionTriple(text string) []int {
	m := versionPattern.FindStringSubmatch(text)
	if m == nil {
		return nil
	}
	out := make([]int, 3)
	for i := range out {
		out[i], _ = strconv.Atoi(m[i+1])
	}
	return out
}

// checkVersion refuses an agent that is too old for the hooks. One that is not
// found or does not tell its version passes.
func (t target) checkVersion(e Env) error {
	if t.minVersion == "" || !t.supported(e.GOOS) {
		return nil
	}
	found := foundVersion(e, t.id)
	if found == nil || slices.Compare(found, versionTriple(t.minVersion)) >= 0 {
		return nil
	}
	return fmt.Errorf("%s %s is too old, the hooks need %s or newer", t.name, dotted(found), t.minVersion)
}

func dotted(v []int) string { return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2]) }

// foundVersion asks the program on the search path, nil if that gives no answer.
func foundVersion(e Env, program string) []int {
	path := findOnPath(e, program)
	if path == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), versionTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version")
	cmd.WaitDelay = 100 * time.Millisecond
	hide(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	return versionTriple(string(out))
}
