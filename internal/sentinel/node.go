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

	"github.com/castrowithcee/qatlas-crew/internal/store"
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
// Own says that Crew downloaded it.
type Node struct {
	Path, Version string
	Own           bool
	Err           error
}

// lookNode is the one place that says which Node runs the check: the programs to try, the one in PATH first and
// then those that Crew downloaded.
func lookNode(l store.Layout) []string {
	var out []string
	if path, err := exec.LookPath("node"); err == nil {
		out = append(out, path)
	}
	return append(out, downloadedNodes(l)...)
}

// FindNode returns the first Node that starts and is recent enough, else what is wrong with the first one.
func FindNode(ctx context.Context, l store.Layout) Node {
	first := pathNode(ctx)
	if first.Err == nil {
		return first
	}
	for _, path := range downloadedNodes(l) {
		n := probe(ctx, path)
		n.Own = true
		if n.Err == nil {
			return n
		}
		if errors.Is(first.Err, ErrNodeMissing) {
			first = n
		}
	}
	return first
}

func pathNode(ctx context.Context) Node {
	path, err := exec.LookPath("node")
	if err != nil {
		return Node{Err: ErrNodeMissing}
	}
	return probe(ctx, path)
}

// probe starts Node once to read its version.
func probe(ctx context.Context, path string) Node {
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
