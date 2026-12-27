package cli

import (
	"fmt"
	"os"
	"reflect"
	"runtime"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/castrowithcee/qatlas-crew/internal/agent/integration"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const (
	noFiles = cobra.ShellCompDirectiveNoFileComp
	anyFile = cobra.ShellCompDirectiveDefault // the shell completes paths
)

// sessionCommands are the commands of "qcrew session", which RunSession runs.
var sessionCommands = []struct {
	name, short string
	named       bool // takes the name of a session
}{
	{"list", "List the sessions and whether they run", false},
	{"attach", "Open the session in this terminal, start it if it does not run", true},
	{"restart", "Replace the server of the session, its programs go on", true},
	{"stop", "End the session with all its programs", true},
	{"delete", "Remove the files of a session that does not run", true},
}

// addOutsideCommands adds the commands that qcrew runs before the tree, so that
// they are completed too. "update" is the real one.
func (c *control) addOutsideCommands(root *cobra.Command) {
	sessions := &cobra.Command{Use: "session", Short: "List, attach, restart, stop or delete background sessions"}
	for _, s := range sessionCommands {
		cmd := &cobra.Command{Use: s.name, Short: s.short, RunE: outside}
		if s.named {
			cmd.Use += " [NAME]"
			cmd.ValidArgsFunction = firstArg(sessionNames)
		}
		sessions.AddCommand(cmd)
	}
	u := &update{stdout: c.stdout, stderr: c.stderr, program: c.program}
	updates := u.command()
	install := updates.RunE
	updates.RunE = func(cmd *cobra.Command, args []string) error {
		if err := c.hereOnly(); err != nil {
			return err
		}
		return install(cmd, args)
	}
	root.AddCommand(sessions, updates,
		&cobra.Command{Use: "version", Short: "Print the version", RunE: outside})
	root.Flags().Bool("default-config", false, "print a settings file with all defaults")
	addMachineCommands(root)
}

// outside is reached only with a global flag in front, which keeps qcrew from
// seeing the command.
func outside(cmd *cobra.Command, _ []string) error {
	return cobracli.Syntax(fmt.Errorf("'%s' takes no flags in front and controls nothing on another machine", cmd.CommandPath()))
}

// hideForeignFlags keeps the global flags of the control commands out of what
// is completed where qcrew does not take them.
func hideForeignFlags(root *cobra.Command, args []string) {
	if len(args) < 2 || (args[0] != cobra.ShellCompRequestCmd && args[0] != cobra.ShellCompNoDescRequestCmd) {
		return
	}
	cmd, _, err := root.Find(args[1 : len(args)-1])
	if err != nil {
		return
	}
	if slices.Contains(args[1:len(args)-1], "--") {
		// Cobra offers required flags even where the program goes.
		cmd.Flags().VisitAll(func(f *pflag.Flag) { delete(f.Annotations, cobra.BashCompOneRequiredFlag) })
	}
	for _, name := range foreignFlags(root, cmd, args) {
		root.PersistentFlags().Lookup(name).Hidden = true
	}
}

// foreignFlags are the global flags that cmd does not take.
func foreignFlags(root, cmd *cobra.Command, args []string) []string {
	top := cmd
	for top.HasParent() && top.Parent() != root {
		top = top.Parent()
	}
	switch path := cmd.CommandPath(); {
	case cmd == root && slices.ContainsFunc(args, isFlag("remote")):
		return []string{"machine", "agent", "output"}
	case cmd == root && slices.ContainsFunc(args, isFlag("machine")):
		return nil
	case cmd == root:
		return []string{"session", "agent", "output"}
	case path == "qcrew session list":
		return []string{"machine", "session", "agent"}
	case slices.Contains([]string{"version", "machine", "session"}, top.Name()):
		return []string{"machine", "session", "agent", "output"}
	case top.Name() == "update":
		return []string{"machine", "session"}
	case top.Name() == "status", top.Name() == "doctor", top.Name() == "api", top.Name() == "config" && path != "qcrew config reload":
		return []string{"machine"}
	}
	return nil
}

func isFlag(name string) func(arg string) bool {
	return func(arg string) bool { return arg == "--"+name || strings.HasPrefix(arg, "--"+name+"=") }
}

// addCompletion adds "qcrew completion" and says what each argument and flag is
// completed with.
func (c *control) addCompletion(root *cobra.Command) {
	root.CompletionOptions.SetDefaultShellCompDirective(noFiles)
	root.InitDefaultCompletionCmd()
	root.InitDefaultHelpCmd()
	for _, cmd := range root.Commands() {
		switch cmd.Name() {
		case "completion":
			cmd.AddCommand(c.elvishCommand())
		case "help":
			cmd.ValidArgsFunction = helpTopics
		}
	}
	for _, m := range api.Methods {
		if m.Command != nil {
			c.completeMethod(root, m)
		}
	}
	c.completeCommon(root)
	_ = root.RegisterFlagCompletionFunc("session", sessionNames)
	_ = root.RegisterFlagCompletionFunc("machine", machineNames)
	_ = root.RegisterFlagCompletionFunc("output", outputFormats)
}

// completeMethod registers what the table says about one command. A flag or
// command that has its completion already keeps it.
func (c *control) completeMethod(root *cobra.Command, m api.Method) {
	spec := m.Command
	cmd, _, err := root.Find(strings.Fields(spec.Path))
	if err != nil {
		return
	}
	if m.Args != nil {
		for _, f := range api.Fields(reflect.TypeOf(m.Args)) {
			if allowed := api.Allowed(m.Args, f.Name); allowed != nil && cmd.Flags().Lookup(flagName(f.Name)) != nil {
				_ = cmd.RegisterFlagCompletionFunc(flagName(f.Name), cobra.FixedCompletions(allowed, noFiles))
			}
		}
	}
	for field, kind := range spec.IDFlags {
		if cmd.Flags().Lookup(flagName(field)) != nil {
			_ = cmd.RegisterFlagCompletionFunc(flagName(field), c.targetValues(kind))
		}
	}
	if m.Name == api.MethodIntegrationInstall || m.Name == api.MethodIntegrationRemove {
		cmd.ValidArgsFunction = firstArg(integrationIDs)
	}
	if spec.Target != "" && spec.IDField != "" && cmd.ValidArgsFunction == nil {
		cmd.ValidArgsFunction = firstArg(c.targetValues(spec.Target))
	}
}

// completeCommon covers the flags that the table does not list: paths, the
// filters by space and tab, and the program after "--".
func (c *control) completeCommon(cmd *cobra.Command) {
	for _, name := range []string{"dir", "cwd", "path", "file"} {
		if cmd.Flags().Lookup(name) != nil {
			_ = cmd.RegisterFlagCompletionFunc(name, c.paths)
		}
	}
	for name, kind := range map[string]api.Kind{"space": api.KindSpace, "tab": api.KindTab, "stack": api.KindStack} {
		if cmd.Flags().Lookup(name) != nil {
			_ = cmd.RegisterFlagCompletionFunc(name, c.targetValues(kind))
		}
	}
	if cmd.CommandPath() == "qcrew agent explain" {
		_ = cmd.RegisterFlagCompletionFunc("target", c.targetValues(api.KindAgent))
	}
	if strings.Contains(cmd.Use, "[-- ") {
		cmd.ValidArgsFunction = c.programAfterDash(cmd.ValidArgsFunction)
	}
	for _, sub := range cmd.Commands() {
		c.completeCommon(sub)
	}
}

// programAfterDash leaves what follows "--" to the shell.
func (c *control) programAfterDash(before cobra.CompletionFunc) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, typed string) ([]string, cobra.ShellCompDirective) {
		switch {
		case c.afterDash:
			return nil, anyFile
		case before == nil:
			return nil, noFiles
		}
		return before(cmd, args, typed)
	}
}

// firstArg completes only the first argument.
func firstArg(values cobra.CompletionFunc) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, typed string) ([]string, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, noFiles
		}
		return values(cmd, args, typed)
	}
}

// paths leaves paths to the shell, which knows only those of this machine.
func (c *control) paths(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	if c.machine != "" {
		return nil, noFiles
	}
	return nil, anyFile
}

func outputFormats(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
	if cmd.CommandPath() == "qcrew session list" {
		return []string{"json"}, noFiles
	}
	return []string{"table", "json", "compact", "toon"}, noFiles
}

func helpTopics(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	target, rest, err := cmd.Root().Find(args)
	if err != nil || len(rest) > 0 {
		return nil, noFiles
	}
	var out []string
	for _, sub := range target.Commands() {
		if sub.IsAvailableCommand() {
			out = append(out, cobra.CompletionWithDesc(sub.Name(), sub.Short))
		}
	}
	return out, noFiles
}

// sessionNames reads the sessions from their files, no server is asked. Those
// of another machine are not known.
func sessionNames(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
	for _, elsewhere := range []string{"remote", "machine"} {
		if f := cmd.Flags().Lookup(elsewhere); f != nil && f.Changed {
			return nil, noFiles
		}
	}
	layout, err := store.Home()
	if err != nil {
		return nil, noFiles
	}
	sessions, err := session.List(layout)
	if err != nil {
		return nil, noFiles
	}
	var out suggestions
	for _, s := range sessions {
		out.add(s.Name, sessionState(s))
	}
	return out.list, noFiles
}

func integrationIDs(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	var out suggestions
	for _, s := range integration.Statuses(integration.FromEnviron(runtime.GOOS, os.Environ())) {
		out.add(s.ID, s.Name)
	}
	slices.Sort(out.list)
	return out.list, noFiles
}
