package cli

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// metadataCommand is the command of a report: its maps are flags of the form
// NAME=VALUE.
func (c *control) metadataCommand(m api.Method, cmd *cobra.Command) {
	targetUse(cmd, m)
	cmd.Long = "Set or clear what a script says about it. Everything is cut to 80 characters and control\n" +
		"characters are dropped. Reports of a source with --seq only count if the number grows."
	values := map[string]func() any{}
	var tokens, clear, labels []string
	for _, f := range api.Fields(reflect.TypeOf(m.Args)) {
		switch {
		case f.Name == m.Command.IDField:
		case f.Name == "tokens":
			cmd.Flags().StringArrayVar(&tokens, "token", nil, "set a named value as NAME=VALUE, repeatable")
			cmd.Flags().StringArrayVar(&clear, "clear-token", nil, "remove the named value, repeatable")
		case f.Name == "state_labels":
			cmd.Flags().StringArrayVar(&labels, "state-label", nil,
				"word for a state as STATE=LABEL (idle, working, blocked, done, unknown), repeatable")
		default:
			values[f.Name] = addFlag(cmd, m.Command, f)
		}
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		params := map[string]any{}
		if err := collect(cmd, m.Args, m.Command, values, params); err != nil {
			return err
		}
		set, err := pairs("token", tokens)
		if err != nil {
			return err
		}
		patch := map[string]*string{}
		for name, v := range set {
			patch[name] = &v
		}
		for _, name := range clear {
			if _, ok := patch[name]; ok {
				return cobracli.Syntax(fmt.Errorf("%s is set and cleared at once", name))
			}
			patch[name] = nil
		}
		if len(patch) > 0 {
			params["tokens"] = patch
		}
		words, err := pairs("state-label", labels)
		if err != nil {
			return err
		}
		if len(words) > 0 {
			params["state_labels"] = words
		}
		return c.run(m, params, args)
	}
}

// pairs reads the NAME=VALUE values of a flag.
func pairs(flag string, in []string) (map[string]string, error) {
	out := map[string]string{}
	for _, s := range in {
		name, value, ok := strings.Cut(s, "=")
		if !ok || name == "" {
			return nil, cobracli.Syntax(fmt.Errorf("--%s takes NAME=VALUE, not %q", flag, visible(s, "")))
		}
		out[name] = value
	}
	return out, nil
}

// moveBlockCommand takes any number of spaces.
func (c *control) moveBlockCommand(m api.Method, cmd *cobra.Command) {
	cmd.Use += " SPACE..."
	cmd.Args = cobra.MinimumNArgs(1)
	cmd.ValidArgsFunction = c.targetValues(api.KindSpace)
	before := cmd.Flags().String("before", "", "space they go in front of, the end if unset")
	_ = cmd.RegisterFlagCompletionFunc("before", cmd.ValidArgsFunction)
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		l, err := c.open()
		if err != nil {
			return err
		}
		defer l.close()
		var p api.SpaceMoveBlock
		for _, in := range args {
			id, err := l.target(api.KindSpace, in)
			if err != nil {
				return err
			}
			p.Spaces = append(p.Spaces, id)
		}
		if *before != "" {
			if p.Before, err = l.target(api.KindSpace, *before); err != nil {
				return err
			}
		}
		return l.call(m.Name, p, nil)
	}
}
