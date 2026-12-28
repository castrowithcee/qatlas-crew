package cli

import (
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// sentinelRule switches one rulebook that sentinel status lists.
func (c *control) sentinelRule(m api.Method, cmd *cobra.Command) {
	cmd.Use += " NAME on|off"
	cmd.Args = cobra.ExactArgs(2)
	cmd.Long = m.Summary + ". NAME is an id that sentinel status shows. A rulebook refuses\n" +
		"commands only while Sentinel is on."
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		if args[1] != "on" && args[1] != "off" {
			return fmt.Errorf("say on or off, not %q", args[1])
		}
		return c.run(m, map[string]any{"name": args[0], "on": args[1] == "on"}, nil)
	}
}

// sentinelHint shows the hint without a text, else changes it.
func (c *control) sentinelHint(m api.Method, cmd *cobra.Command) {
	cmd.Use += " [TEXT]"
	cmd.Args = cobra.MaximumNArgs(1)
	cmd.Long = m.Summary + ". Without TEXT the hint is shown, an empty TEXT brings\n" +
		"back the default."
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		if len(args) == 1 {
			return c.run(m, map[string]any{"hint": strings.TrimSpace(args[0])}, nil)
		}
		l, err := c.open()
		if err != nil {
			return err
		}
		defer l.close()
		var s api.Sentinel
		if err := l.call(api.MethodSentinelStatus, nil, &s); err != nil {
			return err
		}
		return c.write(output.Collection{Columns: []string{"hint"}, Rows: []output.Row{{"hint": s.Rules.Hint}}})
	}
}

// ruleRows lists the rulebooks of sentinel status.
func ruleRows(r api.SentinelRules, row func(id, name, state, detail string)) {
	if r.Problem != "" {
		row("rules", "Rules", "unusable", r.Problem)
	}
	rule := func(b api.SentinelRulebook, name, detail string) {
		state := "off"
		if b.On {
			state = "on"
		}
		if b.Problem != "" {
			state, detail = state+", problem", b.Problem
		}
		if b.Note != "" {
			detail += " " + b.Note
		}
		row(b.Name, name, state, detail)
	}
	if r.Tests.Name != "" {
		rule(r.Tests, "Tests elsewhere", r.Hint)
	}
	for _, b := range r.Own {
		rule(b, "Own rulebook", b.Path)
	}
}
