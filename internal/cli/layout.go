package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func (c *control) layoutExport(m api.Method, cmd *cobra.Command) {
	cmd.Use += " [TAB|SPACE]"
	cmd.Args = cobra.MaximumNArgs(1)
	cmd.Long = "Print the layout of a space as JSON: its stacks with their ratios, and in each the tabs with their\n" +
		"names, directories and the commands they were started with. With a tab it is only that one.\n" +
		"Without an argument it is the tab the command runs in."
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		l, err := c.open()
		if err != nil {
			return err
		}
		defer l.close()
		id, err := l.tabOrSpace(args)
		if err != nil {
			return err
		}
		var res api.Layout
		if err := l.call(m.Name, api.Target{ID: id}, &res); err != nil {
			return err
		}
		return c.writeObject(reflect.ValueOf(res))
	}
}

// tabOrSpace returns the tab or space that args name, without one the own tab.
func (l *link) tabOrSpace(args []string) (state.ID, error) {
	if len(args) == 0 {
		return l.target(api.KindTab, "")
	}
	v, err := l.state()
	if err != nil {
		return "", err
	}
	id, err := v.model.Resolve(args[0])
	if err != nil || !v.has(api.KindTab, id) && !v.has(api.KindSpace, id) {
		return "", fmt.Errorf("no tab or space %q in session %q", visible(args[0], ""), l.session)
	}
	return id, nil
}

func (c *control) layoutApply(m api.Method, cmd *cobra.Command) {
	targetUse(cmd, m)
	cmd.Long = "Build the stacks and tabs of a layout, as 'layout export' prints it, from --file or standard input.\n" +
		"The tabs of its first stack join the active stack of a space, the others get stacks beside it. With\n" +
		"--new-space the layout gets a space of its own, and with --tab it takes the place of that tab and\n" +
		"ends its program. Only the commands in the layout are started. A layout of format 1, whose tabs are\n" +
		"split into panes, gets a stack for each of these panes."
	file := cmd.Flags().String("file", "", "read the layout from this file instead of standard input")
	values := map[string]func() any{}
	for _, f := range api.Fields(reflect.TypeOf(m.Args)) {
		if f.Name == "tab" || f.Name == "new_space" || f.Name == "focus" {
			values[f.Name] = addFlag(cmd, m.Command, f)
		}
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		params := map[string]any{}
		if err := collect(cmd, m.Args, m.Command, values, params); err != nil {
			return err
		}
		elsewhere := cmd.Flags().Changed("tab") || cmd.Flags().Changed("new-space")
		if elsewhere && len(args) > 0 {
			return cobracli.Syntax(errors.New("give SPACE, --tab or --new-space"))
		}
		layout, err := c.readLayout(*file)
		if err != nil {
			return err
		}
		params["layout"] = layout
		l, err := c.open()
		if err != nil {
			return err
		}
		defer l.close()
		if !elsewhere {
			if params["space"], err = l.ownOr(api.KindSpace, args); err != nil {
				return err
			}
		}
		if err := l.resolveFlags(m.Command, params); err != nil {
			return err
		}
		var res api.LayoutApplied
		if err := l.call(m.Name, params, &res); err != nil {
			return err
		}
		return c.writeObject(reflect.ValueOf(res))
	}
}

// ownOr returns what args name, without one that of the pane of the command.
func (l *link) ownOr(kind api.Kind, args []string) (state.ID, error) {
	in := ""
	if len(args) > 0 {
		in = args[0]
	}
	return l.target(kind, in)
}

// readLayout returns the JSON of a layout. The server checks what it says.
func (c *control) readLayout(file string) (json.RawMessage, error) {
	in := c.stdin
	if file != "" && file != "-" {
		f, err := os.Open(file)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		in = f
	} else if isTerminal(in) {
		return nil, cobracli.Syntax(errors.New("give --file or a layout on standard input"))
	}
	b, err := io.ReadAll(io.LimitReader(in, api.MaxLayoutBytes+1))
	switch {
	case err != nil:
		return nil, err
	case len(b) > api.MaxLayoutBytes:
		return nil, fmt.Errorf("the layout is longer than %d bytes", api.MaxLayoutBytes)
	case !json.Valid(b):
		return nil, errors.New("the layout is not JSON")
	}
	return b, nil
}
