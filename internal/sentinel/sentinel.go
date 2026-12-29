// Package sentinel stops dangerous commands of agents in Qatlas Crew. A hook of the agent runs qcrew, which lets
// the embedded cc-safety-net decide with Node. It is a guard rail, not a security boundary.
package sentinel

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const (
	// HookCommand is the first argument of qcrew that RunHook handles; the id of the agent follows it.
	HookCommand = "sentinel-hook"
	// HookTimeout is the time the hook of an agent should allow. It is well above the deadline of RunHook,
	// so that a check that hangs ends in a denial and not in a timeout of the agent.
	HookTimeout = 30 * time.Second

	stateFile   = "state.json"
	stateFormat = 1
)

type saved struct {
	Enabled bool   `json:"enabled"`
	Hint    string `json:"hint,omitempty"` // "" for DefaultHint
}

func (s saved) hint() string {
	if s.Hint == "" {
		return DefaultHint
	}
	return s.Hint
}

func readSaved(dir string) (saved, error) {
	var s saved
	err := store.ReadState(filepath.Join(dir, stateFile), stateFormat, &s)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	return s, err
}

func writeSaved(dir string, s saved) error {
	return store.WriteState(filepath.Join(dir, stateFile), stateFormat, s)
}

// Enabled reports the switch of this machine. It is off until it was switched on.
func Enabled(l store.Layout) (bool, error) {
	s, err := readSaved(l.Sentinel())
	return s.Enabled, err
}

// SetEnabled switches the protection of this machine. It does not switch on without a usable Node, then the error
// is that of FindNode.
func SetEnabled(ctx context.Context, l store.Layout, on bool) error {
	dir, err := ownDir(l)
	if err != nil {
		return err
	}
	if on {
		if n := FindNode(ctx, l); n.Err != nil {
			return n.Err
		}
		if _, err := install(dir); err != nil {
			return err
		}
	}
	s, err := readSaved(dir)
	if err != nil && on {
		return err
	}
	s.Enabled = on
	return writeSaved(dir, s)
}

// ownDir creates the folder of Sentinel, only for the user, and returns its absolute path.
func ownDir(l store.Layout) (string, error) {
	dir, err := filepath.Abs(l.Sentinel())
	if err == nil {
		err = os.MkdirAll(dir, 0o700)
	}
	if err == nil && runtime.GOOS != "windows" {
		err = os.Chmod(dir, 0o700)
	}
	if err != nil {
		return "", fmt.Errorf("prepare the folder of Sentinel: %w", err)
	}
	return dir, nil
}
