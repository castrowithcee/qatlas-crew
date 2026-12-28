package cli

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/doctor"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func (c *control) leftoverList(m api.Method, cmd *cobra.Command) {
	cmd.Args = cobra.NoArgs
	cmd.Long = "List the processes that detached from their terminal and those that closed terminals left behind.\n" +
		"It only reads, nothing is ended. A command line may hold secrets."
	cmd.RunE = func(*cobra.Command, []string) error {
		l, err := c.open()
		if err != nil {
			return err
		}
		defer l.close()
		var res api.Leftovers
		if err := l.call(m.Name, nil, &res); err != nil {
			return err
		}
		return c.write(leftoverRows(res, time.Now()))
	}
}

func (c *control) leftoverEnd(m api.Method, cmd *cobra.Command) {
	cmd.Use += " [ID...]"
	cmd.Long = "End processes of 'leftover list', by their id or with --all every one but known services. Each is asked to\n" +
		"end and then killed. Only what the list shows is taken, so a process id of the system is refused."
	all := cmd.Flags().Bool("all", false, "every process of the list but known services")
	panes := cmd.Flags().StringArray("pane", nil, "with --all: only what came from this pane, as the list names it")
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		if *all == (len(args) > 0) {
			return cobracli.Syntax(errors.New("give IDs of 'leftover list' or --all"))
		}
		if len(*panes) > 0 && !*all {
			return cobracli.Syntax(errors.New("--pane goes with --all"))
		}
		l, err := c.open()
		if err != nil {
			return err
		}
		defer l.close()
		params := api.LeftoverEnd{IDs: args, All: *all}
		for _, pane := range *panes {
			params.Panes = append(params.Panes, state.ID(pane))
		}
		var res api.LeftoverEnded
		if err := l.call(m.Name, params, &res); err != nil {
			return err
		}
		if err := c.write(leftoverRows(api.Leftovers{Processes: res.Ended}, time.Now())); err != nil {
			return err
		}
		if len(res.Left) > 0 {
			var ids []string
			for _, p := range res.Left {
				ids = append(ids, p.ID)
			}
			return fmt.Errorf("still running: %s", visible(strings.Join(ids, " "), ""))
		}
		return nil
	}
}

func leftoverRows(res api.Leftovers, now time.Time) output.Collection {
	out := output.Collection{Columns: []string{
		"id", "pane", "terminal", "pid", "group", "name", "age", "cpu", "memory", "service", "command"}}
	for _, p := range res.Processes {
		terminal := "open"
		if p.Closed {
			terminal = "closed"
		}
		age := ""
		if p.StartedMS != 0 {
			age = now.Sub(time.UnixMilli(p.StartedMS)).Round(time.Second).String()
		}
		out.Rows = append(out.Rows, output.Row{
			"id": p.ID, "pane": string(p.Pane), "terminal": terminal, "pid": p.PID, "group": p.Group, "name": p.Name,
			"age": age, "cpu": (time.Duration(p.CPUMS) * time.Millisecond).String(),
			"memory": doctor.SizeText(p.Memory), "service": p.Service, "command": strings.Join(p.Args, " "),
		})
	}
	return out
}
