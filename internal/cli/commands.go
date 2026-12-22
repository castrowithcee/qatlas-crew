package cli

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

var groups = map[string]string{
	"space": "List, create, focus and close spaces",
	"tab":   "List, create, focus and close tabs",
	"pane":  "List, split, focus, close, read and drive panes",
}

// runner is the work of a command beyond what its table entry says.
type runner func(c *control, m api.Method, cmd *cobra.Command, args []string) error

// own holds the commands whose arguments or output are not the generic ones.
var own = map[string]func(c *control, m api.Method, cmd *cobra.Command){
	api.MethodPaneInput:       (*control).sendCommand,
	api.MethodPaneRead:        (*control).readCommand,
	api.MethodPaneWait:        (*control).waitCommand,
	api.MethodEventsSubscribe: (*control).eventsCommand,
}

// addCommands builds the tree from the method table and the commands that only
// show the state.
func (c *control) addCommands(root *cobra.Command) {
	parents := map[string]*cobra.Command{}
	for _, name := range []string{"space", "tab", "pane"} {
		parents[name] = &cobra.Command{Use: name, Short: groups[name]}
		root.AddCommand(parents[name])
	}
	for _, m := range api.Methods {
		if m.Command == nil {
			continue
		}
		group, name, nested := strings.Cut(m.Command.Path, " ")
		parent := root
		if nested {
			parent = parents[group]
			if parent == nil {
				parent = &cobra.Command{Use: group, Short: "Work with " + group}
				root.AddCommand(parent)
				parents[group] = parent
			}
		} else {
			name = group
		}
		cmd := &cobra.Command{Use: name, Short: m.Summary, Example: "  " + m.Command.Example}
		parent.AddCommand(cmd)
		if build := own[m.Name]; build != nil {
			build(c, m, cmd)
			continue
		}
		c.generic(m, cmd)
	}
	c.listCommands(parents)
	root.AddCommand(c.apiCommand())
}

// targetUse sets the usage and the argument check of a command that takes its
// target and then at most extra arguments.
func targetUse(cmd *cobra.Command, m api.Method, extra ...string) {
	name := strings.ToUpper(string(m.Command.Target))
	if m.Command.Explicit {
		cmd.Use += " " + name
		cmd.Args = cobra.ExactArgs(1)
		return
	}
	cmd.Use += " [" + name + "]"
	for _, e := range extra {
		cmd.Use += " [" + e + "]"
	}
	cmd.Args = cobra.MaximumNArgs(1 + len(extra))
}

// generic makes the flags of a command from the fields of its arguments.
func (c *control) generic(m api.Method, cmd *cobra.Command) {
	var fields []api.Field
	if m.Args != nil {
		fields = api.Fields(reflect.TypeOf(m.Args))
	}
	values := map[string]func() any{}
	program := false
	for _, f := range fields {
		switch {
		case f.Name == m.Command.IDField:
		case f.Name == "command":
			program = true
		default:
			values[f.Name] = addFlag(cmd, m.Command, f)
		}
	}
	max := 0
	if m.Command.IDField != "" {
		targetUse(cmd, m)
		max = 1
	}
	if program {
		cmd.Use += " [-- COMMAND...]"
		cmd.Args = programArgs(max)
	} else if max == 0 {
		cmd.Args = cobra.NoArgs
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		params := map[string]any{}
		if at := cmd.ArgsLenAtDash(); program && at >= 0 {
			params["command"], args = args[at:], args[:at]
		}
		for name, value := range values {
			if flag := flagName(name); cmd.Flags().Changed(flag) {
				v := value()
				if err := checkChoice(m.Command, name, v); err != nil {
					return err
				}
				params[name] = v
			}
		}
		return c.run(m, params, args)
	}
}

// programArgs allows up to max arguments before "--" and any after it.
func programArgs(max int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		n := cmd.ArgsLenAtDash()
		if n < 0 {
			n = len(args)
		}
		if n > max {
			return cobracli.Syntax(fmt.Errorf("unexpected argument %q, a program goes after --", args[max]))
		}
		return nil
	}
}

// run finds the target, calls the method and writes what it returns.
func (c *control) run(m api.Method, params map[string]any, args []string) error {
	l, err := c.open()
	if err != nil {
		return err
	}
	defer l.close()
	if field := m.Command.IDField; field != "" {
		in := ""
		if len(args) > 0 {
			in = args[0]
		}
		if params[field], err = l.target(m.Command.Target, in); err != nil {
			return err
		}
	}
	if dir, ok := params["dir"].(string); ok {
		if params["dir"], err = filepath.Abs(dir); err != nil {
			return err
		}
	}
	if m.Result == nil {
		return l.call(m.Name, params, nil)
	}
	var raw json.RawMessage
	if err := l.call(m.Name, params, &raw); err != nil {
		return err
	}
	result := reflect.New(reflect.TypeOf(m.Result))
	if err := json.Unmarshal(raw, result.Interface()); err != nil {
		return err
	}
	return c.writeObject(result.Elem())
}

func flagName(field string) string { return strings.ReplaceAll(field, "_", "-") }

// addFlag adds the flag of a field and returns how to read its value.
func addFlag(cmd *cobra.Command, spec *api.Command, f api.Field) func() any {
	name, help := flagName(f.Name), f.Doc
	if slices.Contains(spec.Required, f.Name) {
		help += " (required)"
	}
	flags := cmd.Flags()
	var value func() any
	switch f.Type.Kind() {
	case reflect.Bool:
		v := flags.Bool(name, false, help)
		value = func() any { return *v }
	case reflect.Int, reflect.Int64:
		v := flags.Int64(name, 0, help)
		value = func() any { return *v }
	case reflect.Uint64, reflect.Pointer:
		v := flags.Uint64(name, 0, help)
		value = func() any { return *v }
	case reflect.Float64:
		v := flags.Float64(name, 0, help)
		value = func() any { return *v }
	case reflect.Slice:
		v := flags.StringArray(name, nil, help+", repeatable")
		value = func() any { return *v }
	default:
		v := flags.String(name, "", help)
		value = func() any { return *v }
	}
	if slices.Contains(spec.Required, f.Name) {
		_ = cmd.MarkFlagRequired(name) // the flag exists
	}
	return value
}

func checkChoice(spec *api.Command, field string, v any) error {
	choices := spec.Choices[field]
	if s, ok := v.(string); ok && choices != nil && !slices.Contains(choices, s) {
		return cobracli.Syntax(fmt.Errorf("--%s is one of %s", flagName(field), strings.Join(choices, ", ")))
	}
	return nil
}
