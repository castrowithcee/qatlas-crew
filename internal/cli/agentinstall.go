package cli

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func (c *control) agentInstallable(m api.Method, cmd *cobra.Command) {
	cmd.Args = cobra.NoArgs
	cmd.Long = m.Summary + " on the machine of the server."
	cmd.RunE = func(*cobra.Command, []string) error {
		l, err := c.open()
		if err != nil {
			return err
		}
		defer l.close()
		var res api.AgentInstalls
		if err := l.call(m.Name, nil, &res); err != nil {
			return err
		}
		out := output.Collection{Columns: []string{"id", "name", "state", "command", "source", "detail"}}
		for _, a := range res.Agents {
			state, detail := "missing", a.Blocked
			switch {
			case a.Found:
				state, detail = "found", ""
			case detail == "" && a.Root:
				detail = "needs root or administrator rights"
			}
			source := a.Source
			if source == "" {
				source = a.Guide
			}
			out.Rows = append(out.Rows, output.Row{"id": a.ID, "name": a.Name, "state": state,
				"command": a.Command, "source": source, "detail": detail})
		}
		return c.write(out)
	}
}

// agentInstall shows the command, its source and the machine, and runs it only after a yes.
func (c *control) agentInstall(m api.Method, cmd *cobra.Command) {
	cmd.Use += " AGENT"
	cmd.Args = cobra.ExactArgs(1)
	cmd.Long = m.Summary + ". AGENT is an id that agent installable shows. The command, its\n" +
		"source and the machine are shown first. It runs in a new tab of the space used last, where you\n" +
		"can follow it and answer it. Without a terminal to ask in, nothing runs unless --yes is given."
	gate := c.program.AddGate(cmd, cobracli.Gates{Question: true})
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		l, err := c.open()
		if err != nil {
			return err
		}
		defer l.close()
		var list api.AgentInstalls
		if err := l.call(api.MethodAgentInstallList, nil, &list); err != nil {
			return err
		}
		i := slices.IndexFunc(list.Agents, func(a api.AgentInstall) bool { return a.ID == args[0] })
		if i < 0 {
			return fmt.Errorf("unknown agent %q, 'qcrew agent installable' lists them", printable(args[0]))
		}
		a := list.Agents[i]
		switch {
		case a.Found:
			fmt.Fprintln(c.stderr, printable(a.Name)+" is there, nothing to install.")
			return nil
		case a.Blocked != "":
			if a.NeedsNode && list.Node != nil {
				fmt.Fprintln(c.stderr, "'qcrew sentinel download' downloads Node.js after asking.")
			}
			return fmt.Errorf("%s cannot be installed: %s. Guide: %s", printable(a.Name), printable(a.Blocked),
				printable(a.Guide))
		}
		fmt.Fprintf(c.stderr, "%s on %s\nSource: %s\nCommand: %s\n", printable(a.Name), printable(list.Machine),
			printable(a.Source), visible(a.Command, ""))
		if a.Root {
			fmt.Fprintln(c.stderr, "It needs root or administrator rights.")
		}
		question := "Run this command on " + printable(list.Machine) + "?"
		return gate.Run(cobracli.Request{Question: question}, func() error {
			return c.followInstall(l, api.AgentInstallConsent{ID: a.ID, Command: a.Command})
		})
	}
}

// followInstall starts the installation and waits for its end.
func (c *control) followInstall(l *link, consent api.AgentInstallConsent) error {
	var run api.AgentInstallRun
	if err := l.call(api.MethodAgentInstallRun, consent, &run); err != nil {
		return err
	}
	fmt.Fprintf(c.stderr, "The command runs in tab %s. It goes on if this command is stopped.\n", run.Tab)
	for run.Running {
		var next api.AgentInstallRun // an answer leaves out what is false or empty
		if err := l.call(api.MethodAgentInstallRead, api.AgentInstallRef{ID: consent.ID}, &next); err != nil {
			return err
		}
		run = next
	}
	if !run.Found {
		return errors.New(printable(run.Problem))
	}
	if run.Integration {
		fmt.Fprintln(c.stderr, "'qcrew integration install "+consent.ID+"' connects it with Qatlas Crew.")
	}
	code := ""
	if run.ExitCode != nil {
		code = strconv.Itoa(*run.ExitCode)
	}
	return c.write(output.Collection{Columns: []string{"id", "state", "exit_code", "tab"},
		Rows: []output.Row{{"id": run.ID, "state": "installed", "exit_code": code, "tab": string(run.Tab)}}})
}
