package cli

import (
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// listCommands adds "list" below spaces, tabs and panes, which show parts of
// what state.get returns.
func (c *control) listCommands(parents map[string]*cobra.Command) {
	var space, tab string // filters
	add := func(group, short, example string, rows func(view, state.ID, state.ID) output.Collection) *cobra.Command {
		cmd := &cobra.Command{Use: "list", Short: short, Example: "  " + example, Args: cobra.NoArgs}
		cmd.RunE = func(*cobra.Command, []string) error { return c.list(space, tab, rows) }
		parents[group].AddCommand(cmd)
		return cmd
	}
	add("space", "List the spaces", "qcrew space list --output json", spaceRows)
	tabs := add("tab", "List the tabs", "qcrew tab list --space w1", tabRows)
	panes := add("pane", "List the panes", "qcrew pane list --tab w1:t1", paneRows)
	for _, cmd := range []*cobra.Command{tabs, panes} {
		cmd.Flags().StringVar(&space, "space", "", "only those of this space")
	}
	panes.Flags().StringVar(&tab, "tab", "", "only those of this tab")
}

func (c *control) list(space, tab string, rows func(view, state.ID, state.ID) output.Collection) error {
	l, err := c.open()
	if err != nil {
		return err
	}
	defer l.close()
	var spaceID, tabID state.ID
	if space != "" {
		if spaceID, err = l.target(api.KindSpace, space); err != nil {
			return err
		}
	}
	if tab != "" {
		if tabID, err = l.target(api.KindTab, tab); err != nil {
			return err
		}
	}
	v, err := l.state()
	if err != nil {
		return err
	}
	return c.write(rows(v, spaceID, tabID))
}

func spaceRows(v view, _, _ state.ID) output.Collection {
	out := output.Collection{Columns: []string{"short", "id", "name", "tabs", "panes", "agents"}}
	for _, sp := range v.Spaces {
		panes := 0
		for _, t := range sp.Tabs {
			panes += len(t.PaneIDs())
		}
		row := output.Row{"short": v.model.Short(sp.ID), "id": string(sp.ID),
			"name": sp.Name, "tabs": len(sp.Tabs), "panes": panes, "agents": v.AgentStatus[sp.ID]}
		addReported(&out, row, "tokens", pairsText(v.SpaceTokens[sp.ID]))
		out.Rows = append(out.Rows, row)
	}
	return out
}

func tabRows(v view, space, _ state.ID) output.Collection {
	out := output.Collection{Columns: []string{"short", "id", "space", "name", "panes", "agents"}}
	for _, sp := range v.Spaces {
		if space != "" && sp.ID != space {
			continue
		}
		for _, t := range sp.Tabs {
			out.Rows = append(out.Rows, output.Row{"short": v.model.Short(t.ID), "id": string(t.ID),
				"space": string(sp.ID), "name": sp.TabName(t), "panes": len(t.PaneIDs()), "agents": v.AgentStatus[t.ID]})
		}
	}
	return out
}

func paneRows(v view, space, tab state.ID) output.Collection {
	out := output.Collection{Columns: []string{
		"short", "id", "tab", "name", "status", "agent", "agent_status", "dir", "title", "error"}}
	info := map[state.ID]api.Pane{}
	for _, p := range v.Panes {
		info[p.ID] = p
	}
	for _, sp := range v.Spaces {
		for _, t := range sp.Tabs {
			if (space != "" && sp.ID != space) || (tab != "" && t.ID != tab) {
				continue
			}
			for _, id := range t.PaneIDs() {
				p := info[id]
				row := output.Row{"short": v.model.Short(id), "id": string(id), "tab": string(t.ID),
					"name": t.Pane(id).Name, "status": p.Status, "agent": p.Agent, "agent_status": p.AgentStatus,
					"dir": p.Dir, "title": p.Title, "error": p.Error}
				if r := p.Reported; r != nil {
					addReported(&out, row, "reported_title", r.Title)
					addReported(&out, row, "display_agent", r.DisplayAgent)
					addReported(&out, row, "state_labels", pairsText(r.StateLabels))
					addReported(&out, row, "tokens", pairsText(r.Tokens))
				}
				out.Rows = append(out.Rows, row)
			}
		}
	}
	return out
}

// methodInfo is a method as "qcrew api" shows it.
type methodInfo struct {
	Name    string         `json:"name"`
	Summary string         `json:"summary"`
	View    api.ViewNeed   `json:"view,omitempty"`
	Command string         `json:"command,omitempty"`
	Args    map[string]any `json:"args,omitempty"`
	Result  map[string]any `json:"result,omitempty"`
}

func (c *control) apiCommand() *cobra.Command {
	return &cobra.Command{
		Use: "api", Short: "Print the methods of the server with their JSON Schemas", Args: cobra.NoArgs,
		Example: "  qcrew api",
		RunE: func(*cobra.Command, []string) error {
			if c.machine != "" {
				return errors.New("this prints the methods of this qcrew, leave out --machine")
			}
			var out []methodInfo
			for _, m := range api.Methods {
				info := methodInfo{Name: m.Name, Summary: m.Summary, View: m.View,
					Args: api.Schema(m.Args), Result: api.Schema(m.Result)}
				if m.Command != nil {
					info.Command = "qcrew " + m.Command.Path
				}
				out = append(out, info)
			}
			enc := json.NewEncoder(c.stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(out)
		},
	}
}
