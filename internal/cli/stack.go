package cli

import (
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func (c *control) stackList(m api.Method, cmd *cobra.Command) {
	targetUse(cmd, m)
	cmd.ValidArgsFunction = firstArg(c.targetValues(api.KindSpace))
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		return c.inSession(func(l *link) error {
			var p api.StackList
			if len(args) > 0 || l.ownPane() != "" {
				in := ""
				if len(args) > 0 {
					in = args[0]
				}
				var err error
				if p.Space, err = l.target(api.KindSpace, in); err != nil {
					return err
				}
			}
			var res api.Stacks
			if err := l.call(m.Name, p, &res); err != nil {
				return err
			}
			v, err := l.state()
			if err != nil {
				return err
			}
			return c.write(stackRows(v, res))
		})
	}
}

func stackRows(v view, res api.Stacks) output.Collection {
	out := output.Collection{Columns: []string{"short", "id", "x", "y", "cols", "rows", "active", "tab", "tabs"}}
	for _, st := range res.Stacks {
		tabs := make([]string, len(st.Tabs))
		for i, id := range st.Tabs {
			tabs[i] = string(id)
		}
		out.Rows = append(out.Rows, output.Row{"short": v.model.Short(st.ID), "id": string(st.ID),
			"x": st.X, "y": st.Y, "cols": st.Cols, "rows": st.Rows, "active": st.Active,
			"tab": string(st.Tab), "tabs": strings.Join(tabs, ", ")})
	}
	return out
}
