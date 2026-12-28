package cli

import (
	"fmt"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func (c *control) integrationList(m api.Method, cmd *cobra.Command) {
	cmd.Args = cobra.NoArgs
	cmd.RunE = func(*cobra.Command, []string) error {
		l, err := c.open()
		if err != nil {
			return err
		}
		defer l.close()
		var res api.Integrations
		if err := l.call(m.Name, nil, &res); err != nil {
			return err
		}
		out := output.Collection{Columns: []string{"id", "name", "state", "dir", "problem"}}
		agents, people := res.Integrations, c.program.Format() != output.FormatJSON
		if people {
			agents = res.FoundFirst()
		}
		for _, i := range agents {
			state := i.State
			if people {
				state = i.StateText()
			}
			out.Rows = append(out.Rows, output.Row{"id": i.ID, "name": i.Name, "state": state,
				"dir": i.Dir, "problem": i.Problem})
		}
		return c.write(out)
	}
}

// integrationChange installs or removes: it shows the files first, and changes
// them only after a yes.
func (c *control) integrationChange(m api.Method, cmd *cobra.Command) {
	remove := m.Name == api.MethodIntegrationRemove
	cmd.Use += " AGENT"
	cmd.Args = cobra.ExactArgs(1)
	cmd.Long = m.Summary + ". AGENT is an id that integration list shows. The files that\n" +
		"change are shown first. Without a terminal to ask in, nothing changes unless --yes is given."
	gate := c.program.AddGate(cmd, cobracli.Gates{Question: true})
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		l, err := c.open()
		if err != nil {
			return err
		}
		defer l.close()
		var plan api.IntegrationFiles
		params := api.IntegrationPlan{ID: args[0], Remove: remove}
		if err := l.call(api.MethodIntegrationPreview, params, &plan); err != nil {
			return err
		}
		if len(plan.Files) == 0 {
			fmt.Fprintln(c.stderr, "Nothing to change.")
			return c.write(integrationFiles(nil))
		}
		c.showPlan(plan)
		question := "Change these files? A settings file is copied before it is changed."
		return gate.Run(cobracli.Request{Question: question}, func() error {
			var done api.IntegrationFiles
			if err := l.call(m.Name, api.IntegrationRef{ID: args[0]}, &done); err != nil {
				return err
			}
			return c.write(integrationFiles(done.Files))
		})
	}
}

// showPlan writes to standard error, so that standard output holds the result
// alone.
func (c *control) showPlan(plan api.IntegrationFiles) {
	fmt.Fprintln(c.stderr, "Files that change:")
	for _, f := range plan.Files {
		fmt.Fprintf(c.stderr, "  %-6s  %s\n", visible(f.Action, ""), visible(f.Path, ""))
		if f.Backup != "" {
			fmt.Fprintf(c.stderr, "          a copy is kept in %s\n", visible(f.Backup, ""))
		}
	}
}

func integrationFiles(files []api.IntegrationFile) output.Collection {
	out := output.Collection{Columns: []string{"action", "path", "backup"}}
	for _, f := range files {
		out.Rows = append(out.Rows, output.Row{"action": f.Action, "path": f.Path, "backup": f.Backup})
	}
	return out
}
