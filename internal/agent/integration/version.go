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
	path := findOnPath(e, t.id)
	if t.minVersion == "" || path == "" || !t.supported(e.GOOS) {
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
	found := versionTriple(string(out))
	if found == nil || slices.Compare(found, versionTriple(t.minVersion)) >= 0 {
		return nil
	}
	return fmt.Errorf("%s %d.%d.%d is too old, the hooks need %s or newer",
		t.name, found[0], found[1], found[2], t.minVersion)
}
