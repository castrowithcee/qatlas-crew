package cli

import (
	"errors"
	"reflect"
	"time"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func (c *control) eventsWaitCommand(m api.Method, cmd *cobra.Command) {
	cmd.Args = cobra.NoArgs
	cmd.Long = "Wait for the first event of a kind, of the space, tab or pane named if any, and print it.\n" +
		"With --agent-status a pane that has the status already counts.\n\n" +
		"Exit codes: 0 found, 1 failure or events were lost, 2 wrong usage, 3 timeout, 4 what it waits on is gone."
	values := map[string]func() any{}
	for _, f := range api.Fields(reflect.TypeOf(m.Args)) {
		if f.Name != "timeout_ms" {
			values[f.Name] = addFlag(cmd, m.Command, f)
		}
	}
	timeout := cmd.Flags().Duration("timeout", 0, "give up after this time, such as 30s or 5m")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		params := map[string]any{}
		if err := collect(cmd, m.Args, m.Command, values, params); err != nil {
			return err
		}
		if cmd.Flags().Changed("timeout") {
			if *timeout < time.Millisecond {
				return cobracli.Syntax(errors.New("--timeout is at least 1ms"))
			}
			params["timeout_ms"] = timeout.Milliseconds()
		}
		l, err := c.open()
		if err != nil {
			return err
		}
		defer l.close()
		if err := l.resolveFlags(m.Command, params); err != nil {
			return err
		}
		var res api.EventMatch
		if err := l.call(m.Name, params, &res); err != nil {
			return waitError(err)
		}
		if res.Event == api.EventReset {
			return errors.New("events were lost, read the state again")
		}
		return c.writeObject(reflect.ValueOf(res))
	}
}
