package sentinel

import (
	"context"
	"errors"
	"fmt"

	"github.com/castrowithcee/qatlas-crew/internal/agent/integration"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// Guard is the hook that Sentinel puts into the settings of agents.
var Guard = integration.Guard{Command: HookCommand, Timeout: HookTimeout}

// Status is how Sentinel stands on a machine.
type Status struct {
	Enabled bool
	Err     error // the switch cannot be read
	Node    Node
	Agents  []Agent
}

// Agent is an agent that Sentinel can protect. Reason says why it is not protected, Unknown that qcrew cannot
// tell whether it is.
type Agent struct {
	integration.GuardStatus
	Protected bool
	Reason    string
	Unknown   bool
}

// Read returns how Sentinel stands.
func Read(ctx context.Context, l store.Layout, e integration.Env) Status {
	s := Status{Node: FindNode(ctx, l)}
	s.Enabled, s.Err = Enabled(l)
	for _, g := range integration.GuardStatuses(e, Guard) {
		a := Agent{GuardStatus: g}
		switch {
		case s.Err != nil:
			a.Reason = "the switch cannot be read"
		case !s.Enabled:
			a.Reason = "Sentinel is off"
		case g.Problem != "":
			a.Reason = g.Problem
		case !g.Found && !g.HasDir:
			a.Reason = "not found"
		case !g.HasDir:
			a.Reason = "it has not made its settings folder yet, start it once and add its hook then"
		case g.State == integration.GuardMissing:
			a.Reason = "the hook is missing"
		case g.State == integration.GuardOutdated:
			a.Reason = "the hook is out of date"
		case s.Node.Err != nil:
			a.Reason = "Node.js cannot run the check, every call is denied"
		case g.Doubt != "":
			a.Reason, a.Unknown = g.Doubt, g.Unsure
		default:
			a.Protected = true
		}
		s.Agents = append(s.Agents, a)
	}
	return s
}

// Preview returns the files that Set would change. Switching off never fails: Set reports what cannot be removed.
func Preview(ctx context.Context, l store.Layout, e integration.Env, on bool) ([]integration.Change, error) {
	if !on {
		changes, _ := integration.PreviewGuards(e, Guard, true)
		return changes, nil
	}
	if _, err := Enabled(l); err != nil {
		return nil, err
	}
	if n := FindNode(ctx, l); n.Err != nil {
		return nil, n.Err
	}
	return integration.PreviewGuards(e, Guard, false)
}

// Set switches Sentinel and adds or removes the hooks of the agents, and returns the files it changed. A failed
// switching on leaves everything as it was. Switching off removes the hooks also if the switch cannot be written,
// and switches off also if a hook cannot be removed.
func Set(ctx context.Context, l store.Layout, e integration.Env, on bool) ([]integration.Change, error) {
	if !on {
		changes, hookErr := integration.SetGuards(e, Guard, true)
		if hookErr != nil {
			hookErr = fmt.Errorf("remove the hooks: %w", hookErr)
		}
		err := SetEnabled(ctx, l, false)
		if err != nil {
			err = fmt.Errorf("switch Sentinel off: %w", err)
		}
		return changes, errors.Join(hookErr, err)
	}
	was, err := Enabled(l)
	if err != nil {
		return nil, err
	}
	if _, err := integration.PreviewGuards(e, Guard, false); err != nil {
		return nil, err
	}
	// The switch goes first: it checks Node, and it is simple to take back.
	if err := SetEnabled(ctx, l, true); err != nil {
		return nil, err
	}
	changes, err := integration.SetGuards(e, Guard, false)
	if err != nil && !was {
		err = errors.Join(err, SetEnabled(ctx, l, false))
	}
	return changes, err
}
