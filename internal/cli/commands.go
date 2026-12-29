package cli

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

var groups = map[string]string{
	"agent":    "List, start, name, prompt, read, focus and wait for agents, show and reload their detection rules",
	"leftover": "List the processes that terminals left behind",
	"config":   "Check, reload and reset the settings file, or print the defaults",
	"space":    "List, create, focus, rename, move and close spaces",
	"stack":    "List, split, focus, resize and fill the stacks of tabs of a space",
	"tab":      "List, create, open, focus, rename, move and close tabs",
	"pane":     "List, split off, arrange, focus, close, read and drive panes, each in a tab of a stack",
	"layout":   "Save the arrangement of stacks and tabs and build it again",

	"terminal":         "Attach to, watch and control the terminal of a single pane, and name the window",
	"terminal session": "Watch or control a terminal with JSON lines",
	"terminal title":   "Set the title of the clients' terminal windows",

	"worktree":     "List, create, open and remove the worktrees of a repository",
	"notification": "Show notifications of programs to the person at the session",
	"integration":  "List, install and remove the integrations through which agents report their sessions",
	"sentinel":     "Show and switch the guard rail against dangerous commands of agents",
}

// runner is the work of a command beyond what its table entry says.
type runner func(c *control, m api.Method, cmd *cobra.Command, args []string) error

// own holds the commands whose arguments or output are not the generic ones.
var own = map[string]func(c *control, m api.Method, cmd *cobra.Command){
	api.MethodPaneInput:       (*control).sendCommand,
	api.MethodPaneRead:        (*control).readCommand,
	api.MethodStackList:       (*control).stackList,
	api.MethodPaneFocus:       (*control).focusCommand,
	api.MethodPaneKey:         (*control).keysCommand,
	api.MethodPanePaste:       (*control).pasteCommand,
	api.MethodPaneWait:        (*control).waitCommand,
	api.MethodEventsSubscribe: (*control).eventsCommand,
	api.MethodEventsWait:      (*control).eventsWaitCommand,
	api.MethodPaneReportAgent: (*control).reportCommand,

	api.MethodPaneReportMetadata:  (*control).metadataCommand,
	api.MethodSpaceReportMetadata: (*control).metadataCommand,
	api.MethodSpaceMoveBlock:      (*control).moveBlockCommand,
	api.MethodLayoutExport:        (*control).layoutExport,
	api.MethodLayoutApply:         (*control).layoutApply,

	api.MethodTerminalObserve: (*control).observeCommand,
	api.MethodTerminalAttach:  (*control).attachCommand,
	api.MethodTerminalControl: (*control).controlCommand,

	api.MethodAgentList:     (*control).agentList,
	api.MethodAgentGet:      (*control).agentShow,
	api.MethodAgentFocus:    (*control).agentShow,
	api.MethodAgentRead:     (*control).agentRead,
	api.MethodAgentSendKeys: (*control).agentKeys,
	api.MethodAgentWait:     (*control).agentWait,
	api.MethodAgentRename:   (*control).agentRename,
	api.MethodAgentStart:    (*control).agentStart,
	api.MethodAgentPrompt:   (*control).agentPrompt,

	api.MethodAgentRules:       (*control).rulesList,
	api.MethodAgentReloadRules: (*control).rulesList,
	api.MethodConfigReload:     (*control).configReload,

	api.MethodGitWorktrees:      (*control).worktreeList,
	api.MethodGitWorktreeCreate: (*control).worktreeCreate,
	api.MethodGitWorktreeOpen:   (*control).worktreeOpen,
	api.MethodGitWorktreeRemove: (*control).worktreeRemove,

	api.MethodAgentInstallList: (*control).agentInstallable,
	api.MethodAgentInstallRun:  (*control).agentInstall,

	api.MethodIntegrationList:    (*control).integrationList,
	api.MethodIntegrationInstall: (*control).integrationChange,
	api.MethodIntegrationRemove:  (*control).integrationChange,

	api.MethodSentinelStatus:       (*control).sentinelStatus,
	api.MethodSentinelEnable:       (*control).sentinelSwitch,
	api.MethodSentinelDisable:      (*control).sentinelSwitch,
	api.MethodSentinelNodeDownload: (*control).sentinelDownload,
	api.MethodSentinelRule:         (*control).sentinelRule,
	api.MethodSentinelHint:         (*control).sentinelHint,

	api.MethodLeftoverList: (*control).leftoverList,
	api.MethodLeftoverEnd:  (*control).leftoverEnd,
}

// addCommands builds the tree from the method table and the commands that only
// show the state.
func (c *control) addCommands(root *cobra.Command) error {
	parents := map[string]*cobra.Command{}
	for _, name := range []string{"agent", "space", "stack", "tab", "pane", "worktree", "notification", "integration", "sentinel", "config"} {
		parents[name] = &cobra.Command{Use: name, Short: groups[name]}
		root.AddCommand(parents[name])
	}
	parents["agent"].Long = groups["agent"] + ".\n\n'qcrew skill' prints instructions for agents that start and prompt others themselves."
	for _, m := range api.Methods {
		if m.Command == nil || m.Command.Variant {
			continue
		}
		words := strings.Fields(m.Command.Path)
		parent, name := parentOf(root, parents, words), words[len(words)-1]
		cmd := &cobra.Command{Use: name, Short: m.Summary, Example: "  " + m.Command.Example}
		parent.AddCommand(cmd)
		parents[m.Command.Path] = cmd // "events" has commands of its own
		if build := own[m.Name]; build != nil {
			build(c, m, cmd)
			continue
		}
		c.generic(m, cmd)
	}
	c.listCommands(parents)
	c.getCommands(parents)
	c.configCommands(parents["config"])
	root.AddCommand(c.statusCommand())
	parents["agent"].AddCommand(c.explainCommand())
	doctorCmd, err := c.doctorCommand()
	if err != nil {
		return err
	}
	root.AddCommand(c.apiCommand(), c.skillCommand(), doctorCmd)
	return nil
}

// parentOf returns the command that the one of words belongs to, and makes the
// groups that are missing.
func parentOf(root *cobra.Command, parents map[string]*cobra.Command, words []string) *cobra.Command {
	parent := root
	for i := range words[:len(words)-1] {
		path := strings.Join(words[:i+1], " ")
		if parents[path] == nil {
			short := groups[path]
			if short == "" {
				short = "Work with " + path
			}
			parents[path] = &cobra.Command{Use: words[i], Short: short}
			parent.AddCommand(parents[path])
		}
		parent = parents[path]
	}
	return parent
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
	spec := m.Command
	values := map[string]func() any{}
	program := false
	for _, f := range fields {
		switch {
		case f.Name == spec.IDField || slices.Contains(spec.Args, f.Name):
		case f.Name == "command":
			program = true
		default:
			values[f.Name] = addFlag(cmd, spec, f)
		}
	}
	setUse(cmd, m, program)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		params := map[string]any{}
		if at := cmd.ArgsLenAtDash(); program && at >= 0 {
			params["command"], args = args[at:], args[:at]
		}
		args, err := positional(spec, params, args)
		if err != nil {
			return err
		}
		if err := collect(cmd, m.Args, spec, values, params); err != nil {
			return err
		}
		return c.run(m, params, args)
	}
}

// setUse sets the usage and the argument check of a generic command.
func setUse(cmd *cobra.Command, m api.Method, program bool) {
	max := 0
	switch {
	case len(m.Command.Args) > 0 && m.Command.Target == "":
		for _, name := range m.Command.Args {
			cmd.Use += " " + argName(name)
		}
		cmd.Args = cobra.ExactArgs(len(m.Command.Args))
		return
	case len(m.Command.Args) > 0:
		cmd.Args = cobra.ExactArgs(len(m.Command.Args))
		if m.Command.Target != "" {
			cmd.Use += " [" + strings.ToUpper(string(m.Command.Target)) + "]"
			cmd.Args = cobra.RangeArgs(len(m.Command.Args), len(m.Command.Args)+1)
		}
		for _, name := range m.Command.Args {
			cmd.Use += " " + argName(name)
		}
		return
	case m.Command.IDField != "":
		targetUse(cmd, m)
		max = 1
	}
	if program {
		cmd.Use += " [-- COMMAND...]"
		cmd.Args = programArgs(max)
	} else if max == 0 {
		cmd.Args = cobra.NoArgs
	}
}

func argName(field string) string {
	if field == "index" {
		return "POSITION"
	}
	return strings.ToUpper(field)
}

// positional takes the arguments after the target and returns what is left of
// args, which is the target if given.
func positional(spec *api.Command, params map[string]any, args []string) ([]string, error) {
	at := len(args) - len(spec.Args)
	for i, name := range spec.Args {
		v := args[at+i]
		if name != "index" {
			params[name] = v
			continue
		}
		index, err := indexOf(v)
		if err != nil {
			return nil, err
		}
		params[name] = index
	}
	return args[:at], nil
}

// indexOf turns the position people type, from 1 as in short forms, into the
// index of the methods, from 0. A position past the end means the end.
func indexOf(position string) (int, error) {
	n, err := strconv.Atoi(position)
	if err != nil || n < 1 {
		return 0, cobracli.Syntax(fmt.Errorf("POSITION is a number from 1, not %q", visible(position, "")))
	}
	return n - 1, nil
}

// collect puts the flags that were given into params.
func collect(cmd *cobra.Command, args any, spec *api.Command, values map[string]func() any, params map[string]any) error {
	for name, value := range values {
		if cmd.Flags().Changed(flagName(name)) {
			v := value()
			if err := checkChoice(args, name, v); err != nil {
				return err
			}
			params[name] = v
		}
	}
	given := 0
	for _, name := range spec.OneOf {
		if _, ok := params[name]; ok {
			given++
		}
	}
	if len(spec.OneOf) > 0 && given != 1 {
		return cobracli.Syntax(fmt.Errorf("give one of --%s", flagName(strings.Join(spec.OneOf, " and --"))))
	}
	return nil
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
		// A named stack says in which space a tab goes, so the space of this pane does not.
		if m.Command.Elsewhere && in == "" && (l.ownPane() == "" || params["stack"] != nil) {
			// the server picks the target
		} else if params[field], err = l.target(m.Command.Target, in); err != nil {
			return err
		}
	}
	if err := l.resolveFlags(m.Command, params); err != nil {
		return err
	}
	if dir, ok := params["dir"].(string); ok {
		if params["dir"], err = l.path(dir); err != nil {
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

// checkChoice reports a flag of a method with the arguments args whose value is
// not allowed, before a session is opened.
func checkChoice(args any, field string, v any) error {
	choices := api.Allowed(args, field)
	if s, ok := v.(string); ok && choices != nil && !slices.Contains(choices, s) {
		return cobracli.Syntax(fmt.Errorf("--%s is one of %s", flagName(field), strings.Join(choices, ", ")))
	}
	return nil
}

// resolveFlags turns the flags that name objects into IDs.
func (l *link) resolveFlags(spec *api.Command, params map[string]any) error {
	for name, kind := range spec.IDFlags {
		in, ok := params[name].(string)
		switch {
		case ok:
			id, err := l.target(kind, in)
			if err != nil {
				return err
			}
			params[name] = id
		case kind == api.KindSpace && spec.Target == api.KindTab:
			v, err := l.state()
			if err != nil {
				return err
			}
			sp, _, err := v.model.FindTab(params[spec.IDField].(state.ID))
			if err != nil {
				return err
			}
			params[name] = sp.ID
		}
	}
	return nil
}
