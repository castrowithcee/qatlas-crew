// The commands on agents and their arguments follow herdr
// (src/cli/agent/bindings.rs), Copyright herdr contributors, licensed under the
// Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package cli

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

const agentTargetHelp = "TARGET is the ID or short form of a pane with an agent, else the name of an agent, else the name of\n" +
	"a pane with one, else the id of an agent such as claude, if only one pane has it."

// withAgent connects and calls fn.
func (c *control) withAgent(fn func(*link) error) error {
	l, err := c.open()
	if err != nil {
		return err
	}
	defer l.close()
	return fn(l)
}

func (c *control) agentList(m api.Method, cmd *cobra.Command) {
	cmd.Args = cobra.NoArgs
	cmd.RunE = func(*cobra.Command, []string) error {
		return c.withAgent(func(l *link) error {
			var res api.Agents
			if err := l.call(m.Name, nil, &res); err != nil {
				return err
			}
			return c.write(agentRows(res))
		})
	}
}

func agentRows(res api.Agents) output.Collection {
	out := output.Collection{Columns: []string{"short", "pane", "agent_name", "name", "agent", "status", "dir", "title"}}
	for _, a := range res.Agents {
		out.Rows = append(out.Rows, output.Row{"short": a.Short, "pane": string(a.Pane), "agent_name": a.AgentName, "name": a.Name,
			"agent": a.Agent, "status": a.Status, "dir": a.Dir, "title": a.Title})
	}
	return out
}

// agentShow is get and focus: it writes the agent that the method returns.
func (c *control) agentShow(m api.Method, cmd *cobra.Command) {
	cmd.Use += " TARGET"
	cmd.Args = cobra.ExactArgs(1)
	cmd.Long = m.Summary + ".\n\n" + agentTargetHelp
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		return c.withAgent(func(l *link) error {
			var res api.AgentInfo
			if err := l.call(m.Name, api.AgentTarget{Target: args[0]}, &res); err != nil {
				return err
			}
			return c.writeObject(reflect.ValueOf(res))
		})
	}
}

func (c *control) agentRead(m api.Method, cmd *cobra.Command) {
	cmd.Use += " TARGET"
	cmd.Args = cobra.ExactArgs(1)
	cmd.Long = m.Summary + " as plain text.\n\n" + agentTargetHelp
	p := api.AgentRead{}
	cmd.Flags().StringVar(&p.Source, "source", api.AgentSourceRecent, "visible, recent, recent-unwrapped or detection")
	cmd.Flags().IntVar(&p.Lines, "lines", 0, "only the last so many lines, at most 1000 (recent keeps 80 without)")
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		p.Target, p.Source = args[0], strings.ReplaceAll(p.Source, "_", "-")
		if err := checkChoice(m.Command, "source", p.Source); err != nil {
			return err
		}
		if p.Lines < 0 {
			return cobracli.Syntax(errors.New("--lines is not negative"))
		}
		return c.withAgent(func(l *link) error {
			var res api.PaneText
			if err := l.call(m.Name, p, &res); err != nil {
				return err
			}
			return c.writeText(res)
		})
	}
}

func (c *control) agentKeys(m api.Method, cmd *cobra.Command) {
	cmd.Use += " TARGET KEY..."
	cmd.Args = cobra.MinimumNArgs(2)
	cmd.Long = m.Summary + ". A KEY is written as for 'pane keys', such as esc or ctrl+c.\n" +
		"Nothing is sent unless every name is known.\n\n" + agentTargetHelp
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		keys, err := parseKeys(args[1:])
		if err != nil {
			return err
		}
		return c.withAgent(func(l *link) error {
			return l.call(m.Name, api.AgentSendKeys{Target: args[0], Keys: keys}, nil)
		})
	}
}

func (c *control) agentWait(m api.Method, cmd *cobra.Command) {
	cmd.Use += " TARGET"
	cmd.Args = cobra.ExactArgs(1)
	cmd.Long = m.Summary + ". Without --until it waits for idle, done or blocked, and returns at once\n" +
		"if the agent has that status. done is finished work that nobody has looked at yet.\n" +
		"Without --timeout it waits without limit.\n\n" + agentTargetHelp + "\n\n" +
		"Exit codes: 0 reached, 1 failure, 2 wrong usage, 3 timeout, 4 the agent ended."
	var p api.AgentWait
	cmd.Flags().StringArrayVar(&p.Until, "until", nil, "status to wait for: idle, working, blocked, done or unknown, repeatable")
	timeout := cmd.Flags().String("timeout", "", "give up after this time, in milliseconds or such as 30s or 5m")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		p.Target = args[0]
		for _, status := range p.Until {
			if err := checkChoice(m.Command, "until", status); err != nil {
				return err
			}
		}
		if err := timeoutFlag(cmd, *timeout, &p.TimeoutMS); err != nil {
			return err
		}
		return c.withAgent(func(l *link) error { return c.showAgent(l, m.Name, p) })
	}
}

// milliseconds reads a timeout: a number of milliseconds, as herdr takes it, or
// a duration.
func milliseconds(in string) (int64, error) {
	ms, err := strconv.ParseInt(in, 10, 64)
	if err != nil {
		var d time.Duration
		d, err = time.ParseDuration(in)
		ms = d.Milliseconds()
	}
	if err != nil || ms < 1 {
		return 0, cobracli.Syntax(fmt.Errorf("--timeout is at least 1ms, not %q", visible(in, "")))
	}
	return ms, nil
}

// agentWaitError gives what a script tells apart its own exit codes.
func agentWaitError(err error) error {
	var refused *proto.Error
	if errors.As(err, &refused) {
		switch refused.Code {
		case api.CodeTimeout:
			return exitWithCode(ExitTimeout, err)
		case api.CodeAgentEnded:
			return exitWithCode(ExitPaneEnded, err)
		case api.CodeAgentBlocked:
			return exitWithCode(ExitAgentBlocked, err)
		case api.CodePromptStalled:
			return exitWithCode(ExitPromptStalled, err)
		}
	}
	return err
}
