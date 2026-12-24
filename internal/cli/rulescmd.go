// "agent rules" and "agent reload-rules" follow herdr's "server agent-manifests"
// and "server reload-agent-manifests" (src/cli/server.rs), Copyright herdr
// contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package cli

import (
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// rulesList is "agent rules" and "agent reload-rules": both write the rules
// that are in use afterwards.
func (c *control) rulesList(m api.Method, cmd *cobra.Command) {
	cmd.Args = cobra.NoArgs
	cmd.RunE = func(*cobra.Command, []string) error {
		return c.withAgent(func(l *link) error {
			var res api.AgentRules
			if err := l.call(m.Name, nil, &res); err != nil {
				return err
			}
			out := output.Collection{Columns: []string{"agent", "source", "version", "path", "warning"}}
			for _, r := range res.Rules {
				out.Rows = append(out.Rows, output.Row{"agent": r.Agent, "source": r.Source, "version": r.Version,
					"path": r.Path, "warning": r.Warning})
			}
			return c.write(out)
		})
	}
}
