package cli

import (
	"fmt"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func (c *control) sentinelStatus(m api.Method, cmd *cobra.Command) {
	cmd.Args = cobra.NoArgs
	cmd.Long = m.Summary + ". Sentinel is a guard rail against dangerous commands of agents\n" +
		"in Qatlas Crew, not a security boundary."
	cmd.RunE = func(*cobra.Command, []string) error {
		l, err := c.open()
		if err != nil {
			return err
		}
		defer l.close()
		var res api.Sentinel
		if err := l.call(m.Name, nil, &res); err != nil {
			return err
		}
		return c.write(sentinelRows(res))
	}
}

func sentinelRows(s api.Sentinel) output.Collection {
	out := output.Collection{Columns: []string{"id", "name", "state", "detail"}}
	row := func(id, name, state, detail string) {
		out.Rows = append(out.Rows, output.Row{"id": id, "name": name, "state": state, "detail": detail})
	}
	state := "off"
	if s.Enabled {
		state = "on"
	}
	if s.Problem != "" {
		state = "unreadable"
	}
	row("sentinel", "Sentinel", state, s.Problem)
	if s.Node.Problem != "" {
		row("node", "Node.js", "unusable", s.Node.Problem)
	} else {
		row("node", "Node.js", s.Node.Version, s.Node.Path)
	}
	for _, a := range s.Agents {
		state := "not protected"
		if a.Protected {
			state = "protected"
		}
		row(a.ID, a.Name, state, a.Reason)
	}
	return out
}

// sentinelSwitch switches on or off: it shows the files first, and changes them only after a yes. Without a file
// to change there is nothing to ask.
func (c *control) sentinelSwitch(m api.Method, cmd *cobra.Command) {
	off := m.Name == api.MethodSentinelDisable
	cmd.Args = cobra.NoArgs
	cmd.Long = m.Summary + ". The files that change are shown first. Without a terminal to ask in,\n" +
		"no file changes unless --yes is given."
	gate := c.program.AddGate(cmd, cobracli.Gates{Question: true})
	cmd.RunE = func(*cobra.Command, []string) error {
		l, err := c.open()
		if err != nil {
			return err
		}
		defer l.close()
		var plan api.IntegrationFiles
		if err := l.call(api.MethodSentinelPreview, api.SentinelPlan{Off: off}, &plan); err != nil {
			return err
		}
		change := func() error {
			var done api.IntegrationFiles
			if err := l.call(m.Name, nil, &done); err != nil {
				return err
			}
			return c.write(integrationFiles(done.Files))
		}
		if len(plan.Files) == 0 {
			fmt.Fprintln(c.stderr, "No file changes.")
			return change()
		}
		c.showPlan(plan)
		question := "Change these files? A settings file is copied before it is changed."
		return gate.Run(cobracli.Request{Question: question}, change)
	}
}
