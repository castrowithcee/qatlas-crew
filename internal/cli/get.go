package cli

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// getCommands adds "get" and "pane current": one row of the list of its kind.
func (c *control) getCommands(parents map[string]*cobra.Command) {
	add := func(kind api.Kind, name, short, example string, rows func(view, state.ID, state.ID) output.Collection) {
		cmd := &cobra.Command{Use: name, Short: short, Example: "  " + example, Args: cobra.NoArgs}
		if name == "get" {
			cmd.Use += " [" + strings.ToUpper(string(kind)) + "]"
			cmd.Args = cobra.MaximumNArgs(1)
			cmd.ValidArgsFunction = firstArg(c.targetValues(kind))
		}
		cmd.RunE = func(_ *cobra.Command, args []string) error {
			in := ""
			if len(args) > 0 {
				in = args[0]
			}
			return c.get(kind, in, rows)
		}
		parents[string(kind)].AddCommand(cmd)
	}
	add(api.KindSpace, "get", "Show a space", "qcrew space get w2", spaceRows)
	add(api.KindTab, "get", "Show a tab", "qcrew tab get w1:t2", tabRows)
	add(api.KindPane, "get", "Show a pane", "qcrew pane get w1:p2 --output json", paneRows)
	add(api.KindPane, "current", "Show the pane this command runs in", "qcrew pane current", paneRows)
}

func (c *control) get(kind api.Kind, in string, rows func(view, state.ID, state.ID) output.Collection) error {
	l, err := c.open()
	if err != nil {
		return err
	}
	defer l.close()
	id, err := l.target(kind, in)
	if err != nil {
		return err
	}
	v, err := l.state()
	if err != nil {
		return err
	}
	all := rows(v, "", "")
	all.Rows = slices.DeleteFunc(all.Rows, func(r output.Row) bool { return r["id"] != string(id) })
	if len(all.Rows) == 0 {
		return fmt.Errorf("no %s %q in session %q", kind, visible(in, ""), l.session)
	}
	return c.write(all)
}

// addReported adds a column, only once a row has something for it, so that
// lists without reports stay as they are.
func addReported(out *output.Collection, row output.Row, column, value string) {
	if value == "" {
		return
	}
	if !slices.Contains(out.Columns, column) {
		out.Columns = append(out.Columns, column)
	}
	row[column] = value
}

// pairsText writes named values in the order of their names.
func pairsText(m map[string]string) string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(m)) {
		out = append(out, name+"="+m[name])
	}
	return strings.Join(out, ", ")
}
