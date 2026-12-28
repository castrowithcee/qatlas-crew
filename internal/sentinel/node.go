package sentinel

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	minNodeMajor = 22
	probeTimeout = 10 * time.Second
)

// Why there is no usable Node.
var (
	ErrNodeMissing = errors.New("Node.js was not found in PATH")
	ErrNodeTooOld  = fmt.Errorf("Node.js is older than version %d", minNodeMajor)
	ErrNodeBroken  = errors.New("Node.js does not start")
)

// Node is what the search for Node found. Path and Version are empty where unknown, Err is nil for a usable one.
type Node struct {
	Path, Version string
	Err           error
}

// lookNode is the one place that says which Node runs the check.
func lookNode() (string, error) {
	path, err := exec.LookPath("node")
	if err != nil {
		return "", ErrNodeMissing
	}
	return path, nil
}

// FindNode looks for Node and starts it once to read its version.
func FindNode(ctx context.Context) Node {
	path, err := lookNode()
	if err != nil {
		return Node{Err: err}
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	out, errOut, err := runTree(ctx, path, nil, nodeEnv(), "--version")
	n := Node{Path: path, Version: strings.TrimSpace(string(out))}
	major, _, _ := strings.Cut(strings.TrimPrefix(n.Version, "v"), ".")
	v, convErr := strconv.Atoi(major)
	switch {
	case err != nil:
		n.Version, n.Err = "", fmt.Errorf("%w: %s", ErrNodeBroken, cause(err, errOut))
	case convErr != nil:
		n.Version, n.Err = "", fmt.Errorf("%w: it reports no version", ErrNodeBroken)
	case v < minNodeMajor:
		n.Err = fmt.Errorf("%w: %s is %s", ErrNodeTooOld, path, n.Version)
	}
	return n
}

// nodeEnv is the environment of the caller without what could change how Node or the check behave.
func nodeEnv(extra ...string) []string {
	var env []string
next:
	for _, v := range os.Environ() {
		name, _, _ := strings.Cut(v, "=")
		for _, prefix := range []string{"CC_SAFETY_NET_", "SAFETY_NET_", "NODE_", "OPENSSL_CONF"} {
			if strings.HasPrefix(strings.ToUpper(name), prefix) {
				continue next
			}
		}
		env = append(env, v)
	}
	return append(env, extra...)
}
