// The forms and flags of "agent explain" follow herdr
// (src/cli/agent/bindings.rs), Copyright herdr contributors, licensed under the
// Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package cli

import (
	"errors"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/agent"
	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// ruleDirs are where own and downloaded detection rules live, "" without a
// home.
func ruleDirs() (own, downloaded string) {
	layout, err := store.Home()
	if err != nil {
		return "", ""
	}
	return layout.AgentRules(), layout.AgentRulesCache()
}

// explainArgs are the arguments of one run of "agent explain".
type explainArgs struct {
	o            agent.ExplainOptions
	target       string
	format       string
	json         bool
	liveExcluded []string // flags that describe a screen of one's own
}

// explainCommand needs a server only with --target: otherwise it reads rules
// and a screen. herdr's "--file PATH --agent LABEL" works as it is: --agent is
// the agent mode of every command, which leaves LABEL as AGENT.
func (c *control) explainCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use: "explain [AGENT]", Short: "Show which detection rule matches a screen", Args: cobra.MaximumNArgs(1),
		Long: "Shows which detection rule decides the state of an agent: for the screen read from\n" +
			"standard input or --file, without a server, or with --target for a running agent.\n\n" + agentTargetHelp,
		Example:           "  qcrew agent explain claude --file screen.txt --all\n  qcrew agent explain --target w1:p2",
		ValidArgsFunction: completeAgentIDs,
	}
	a := &explainArgs{liveExcluded: []string{"file", "title", "progress"}}
	flags := cmd.Flags()
	flags.StringVar(&a.target, "target", "", "explain this running agent")
	flags.StringVar(&a.o.File, "file", "", "read the screen from this file instead of standard input")
	flags.StringVar(&a.o.Title, "title", "", "terminal title (OSC) to test the osc_title regions")
	flags.StringVar(&a.o.Progress, "progress", "", "progress text (OSC) to test the osc_progress regions")
	flags.BoolVar(&a.o.All, "all", false, "list every rule, not only the winner")
	flags.BoolVarP(&a.o.Verbose, "verbose", "v", false, "list every rule with what it looks for and saw")
	flags.BoolVar(&a.json, "json", false, "print JSON, as --format json")
	flags.StringVar(&a.format, "format", "text", "text or json")
	_ = cmd.RegisterFlagCompletionFunc("format",
		cobra.FixedCompletions([]string{"text", "json"}, cobra.ShellCompDirectiveNoFileComp))
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if err := a.check(cmd, args); err != nil {
			return cobracli.Syntax(err)
		}
		if c.machine != "" && a.target == "" {
			return cobracli.Syntax(errors.New("--machine needs a --target, without one the screen is explained on this machine"))
		}
		a.o.JSON = a.json || a.format == "json" || c.program.Format() == output.FormatJSON
		if a.target != "" {
			if err := c.liveExplain(a); err != nil {
				return err
			}
		}
		own, cache := ruleDirs()
		return agent.WriteExplain(c.stdout, c.stdin, a.o, own, cache)
	}
	return cmd
}

// check puts the agent into the options and refuses flags that do not go
// together.
func (a *explainArgs) check(cmd *cobra.Command, args []string) error {
	changed := cmd.Flags().Changed
	switch {
	case a.format != "text" && a.format != "json":
		return errors.New("--format is one of text, json")
	case changed("target"):
		if len(args) > 0 || slices.ContainsFunc(a.liveExcluded, changed) {
			return errors.New("--target goes without AGENT, --file, --title and --progress")
		}
	case len(args) == 0:
		return errors.New("name the AGENT or a --target")
	default:
		a.o.Agent = args[0]
	}
	return nil
}

// liveExplain takes what the rules look at from a running agent.
func (c *control) liveExplain(a *explainArgs) error {
	return c.withAgent(func(l *link) error {
		var res api.AgentDetection
		if err := l.call(api.MethodAgentExplain, api.AgentTarget{Target: a.target}, &res); err != nil {
			return err
		}
		a.o.Agent, a.o.Skipped, a.o.State = res.Agent, res.Skipped, agent.State(res.State)
		a.o.Live = &agent.Input{Screen: res.Screen, OSCTitle: res.Title, OSCProgress: res.Progress}
		return nil
	})
}

func completeAgentIDs(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	var ids []string
	own, _ := ruleDirs()
	if cat, err := agent.Load(own); err == nil {
		ids = slices.Clone(cat.IDs())
	}
	return ids, cobra.ShellCompDirectiveNoFileComp
}

// explainFlags lets the long flags of "agent explain" be written with one dash,
// as they could before.
func explainFlags(args []string) []string {
	if len(args) < 2 || args[0] != "agent" || args[1] != "explain" {
		return args
	}
	out := slices.Clone(args)
	for i, a := range out {
		name, _, _ := strings.Cut(a, "=")
		if slices.Contains([]string{"-file", "-title", "-progress", "-all"}, name) {
			out[i] = "-" + a
		}
	}
	return out
}
