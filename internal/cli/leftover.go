package cli

import (
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/doctor"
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

func leftoverRows(res api.Leftovers, now time.Time) output.Collection {
	out := output.Collection{Columns: []string{
		"pane", "terminal", "pid", "group", "name", "age", "cpu", "memory", "service", "command"}}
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
			"pane": string(p.Pane), "terminal": terminal, "pid": p.PID, "group": p.Group, "name": p.Name,
			"age": age, "cpu": (time.Duration(p.CPUMS) * time.Millisecond).String(),
			"memory": doctor.SizeText(p.Memory), "service": p.Service, "command": strings.Join(p.Args, " "),
		})
	}
	return out
}
