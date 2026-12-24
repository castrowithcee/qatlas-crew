// The commands that name, start and prompt agents follow herdr
// (src/cli/agent/bindings.rs), Copyright herdr contributors, licensed under the
// Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package cli

import (
	"errors"
	"reflect"
	"strings"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/api"
)

const agentNameHelp = "NAME has lowercase letters, digits, '-' and '_', starts with a letter, has at most 32 characters and\n" +
	"does not look like an ID or a short form. It is unique in the session, independent of the name of the\n" +
	"pane, moves with the pane and ends with the agent."

const agentWorkExits = "Exit codes: 0 done, 1 failure, 2 wrong usage, 3 timeout, 4 the agent ended, 6 the agent asks something"

// showAgent calls a method that returns an agent, and writes that.
func (c *control) showAgent(l *link, method string, params any) error {
	var res api.AgentInfo
	if err := l.call(method, params, &res); err != nil {
		return agentWaitError(err)
	}
	return c.writeObject(reflect.ValueOf(res))
}

func (c *control) agentRename(m api.Method, cmd *cobra.Command) {
	cmd.Use += " TARGET NAME|--clear"
	cmd.Long = m.Summary + ", or take its name away with --clear.\n\n" + agentNameHelp + "\n\n" + agentTargetHelp
	none := cmd.Flags().Bool("clear", false, "take the name away")
	cmd.Args = func(_ *cobra.Command, args []string) error {
		if *none && len(args) != 1 || !*none && len(args) != 2 {
			return cobracli.Syntax(errors.New("give TARGET and either NAME or --clear"))
		}
		return nil
	}
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		p := api.AgentRename{Target: args[0]}
		if !*none {
			if p.Name = args[1]; p.Name == "" { // mostly an empty variable of a script
				return cobracli.Syntax(errors.New("NAME is empty, --clear takes the name away"))
			}
		}
		return c.withAgent(func(l *link) error { return c.showAgent(l, m.Name, p) })
	}
}

func (c *control) agentStart(m api.Method, cmd *cobra.Command) {
	cmd.Use += " NAME --kind KIND --pane PANE [-- ARGUMENT...]"
	cmd.Args = func(cmd *cobra.Command, args []string) error {
		if n := cmd.ArgsLenAtDash(); n == 1 || n < 0 && len(args) == 1 {
			return nil
		}
		return cobracli.Syntax(errors.New("give one NAME, arguments of the agent go after --"))
	}
	cmd.Long = m.Summary + " and wait until it is ready for a prompt.\n" +
		"The arguments after -- are passed to the agent. Without --timeout it has 30 seconds, at most 5 minutes.\n" +
		"If it does not get ready in that time, the name is free again.\n\n" + agentNameHelp + "\n\n" +
		agentWorkExits + "\nbefore it is ready, such as whether to trust the folder. It then has its name and waits in its pane."
	p := api.AgentStart{}
	cmd.Flags().StringVar(&p.Kind, "kind", "", "agent to start, such as claude (required)")
	pane := cmd.Flags().String("pane", "", "pane whose shell waits for a command (required)")
	timeout := cmd.Flags().String("timeout", "", "give up after this time, in milliseconds or such as 30s or 5m")
	for _, name := range m.Command.Required {
		_ = cmd.MarkFlagRequired(name) // the flags exist
	}
	_ = cmd.RegisterFlagCompletionFunc("kind", agentKinds)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		p.Name, p.Args = args[0], args[1:]
		if err := timeoutFlag(cmd, *timeout, &p.TimeoutMS); err != nil {
			return err
		}
		return c.withAgent(func(l *link) (err error) {
			if p.Pane, err = l.target(api.KindPane, *pane); err != nil {
				return err
			}
			return c.showAgent(l, m.Name, p)
		})
	}
}

func agentKinds(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	catalog, err := agent.Load("")
	if err != nil {
		return nil, noFiles
	}
	return catalog.Kinds(), noFiles
}

func (c *control) agentPrompt(m api.Method, cmd *cobra.Command) {
	cmd.Use += " TARGET [TEXT]"
	cmd.Args = cobra.RangeArgs(1, 2)
	cmd.Long = m.Summary + " and send it off. Without TEXT it is read from standard input. TEXT that\n" +
		"begins with a dash goes after --.\n\n" +
		"An agent at work gets the prompt too. One that asks something gets nothing. Text of several lines is\n" +
		"only sent to a program that accepts pasted text.\n\n" +
		"With --wait the agent has 5 seconds to begin its work. The command then waits until it is idle, done or\n" +
		"blocked, or has a status of --until. If the agent was at work before, that can be the end of that work.\n\n" +
		agentTargetHelp + "\n\n" + agentWorkExits + ",\n7 the agent did not begin to work."
	p := api.AgentPrompt{}
	flags := cmd.Flags()
	flags.BoolVar(&p.Wait, "wait", false, "wait until the agent has a status after the prompt")
	flags.StringArrayVar(&p.Until, "until", nil, "with --wait: idle, working, blocked, done or unknown, repeatable")
	timeout := flags.String("timeout", "", "with --wait: stop waiting after this time, in milliseconds or such as 30s or 5m")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if !p.Wait && (flags.Changed("until") || flags.Changed("timeout")) {
			return cobracli.Syntax(errors.New("--until and --timeout need --wait"))
		}
		for _, status := range p.Until {
			if err := checkChoice(m.Command, "until", status); err != nil {
				return err
			}
		}
		if err := timeoutFlag(cmd, *timeout, &p.TimeoutMS); err != nil {
			return err
		}
		text, err := c.sendText(args, false)
		if err != nil {
			return err
		}
		p.Target, p.Text = args[0], string(text)
		if len(args) == 1 {
			p.Text = strings.TrimRight(p.Text, "\r\n") // the end of the last line is not part of it
		}
		if p.Text == "" {
			return cobracli.Syntax(errors.New("the prompt is empty"))
		}
		return c.withAgent(func(l *link) error { return c.showAgent(l, m.Name, p) })
	}
}

// timeoutFlag reads --timeout if it was given.
func timeoutFlag(cmd *cobra.Command, in string, ms *int64) (err error) {
	if cmd.Flags().Changed("timeout") {
		*ms, err = milliseconds(in)
	}
	return err
}
