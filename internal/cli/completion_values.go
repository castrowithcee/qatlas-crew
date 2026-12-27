package cli

import (
	"strings"
	"time"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// completionTimeout bounds the whole look at the running session, from
// connecting to the answer: somebody waits at the Tab key.
const completionTimeout = 300 * time.Millisecond

const maxDescription = 80

// suggestions are values to complete, each with a description. Names and titles
// come from programs and other callers: a shell may run what it reads.
type suggestions struct {
	list []string
	seen map[string]bool
}

// add takes value only if it is plain enough for every shell to insert.
func (s *suggestions) add(value, description string) {
	if !plainValue(value) || s.seen[value] {
		return
	}
	if s.seen == nil {
		s.seen = map[string]bool{}
	}
	s.seen[value] = true
	s.list = append(s.list, cobra.CompletionWithDesc(value, plainText(description)))
}

func plainValue(v string) bool {
	return v != "" && v[0] != '-' &&
		strings.Trim(v, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789._:-") == ""
}

// plainText is one line without tabs, control or format characters.
func plainText(s string) string {
	s = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, s)
	r := []rune(strings.Join(strings.Fields(s), " "))
	return string(r[:min(len(r), maxDescription)])
}

// ask calls a method of the running server of the session and gives up after
// completionTimeout. It never starts a server and never connects to another
// machine. result is only to be read if it reports success.
func (c *control) ask(method string, result any) bool {
	if c.machine != "" {
		return false
	}
	done := make(chan error, 1)
	go func() {
		done <- c.inSession(func(l *link) error { return l.call(method, nil, result) })
	}()
	select {
	case err := <-done:
		return err == nil
	case <-time.After(completionTimeout):
		return false // the process ends soon, with the connection
	}
}

// targetValues completes what names an object of this kind.
func (c *control) targetValues(kind api.Kind) cobra.CompletionFunc {
	return func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		var out suggestions
		if kind == api.KindAgent {
			var res api.Agents
			if c.ask(api.MethodAgentList, &res) {
				addAgents(&out, res.Agents)
			}
			return out.list, noFiles
		}
		var st api.State
		if c.ask(api.MethodStateGet, &st) {
			addObjects(&out, view{State: st, model: &state.Session{Spaces: st.Spaces}}, kind)
		}
		return out.list, noFiles
	}
}

func addObjects(out *suggestions, v view, kind api.Kind) {
	add := func(id state.ID, description string) {
		out.add(v.model.Short(id), description)
		out.add(string(id), description)
	}
	panes := map[state.ID]api.Pane{}
	for _, p := range v.Panes {
		panes[p.ID] = p
	}
	for _, sp := range v.Spaces {
		if kind == api.KindSpace {
			add(sp.ID, sp.Name)
			continue
		}
		if kind == api.KindStack {
			for _, st := range sp.Stacks() {
				var names []string
				for _, t := range sp.StackTabs(st.ID) {
					names = append(names, v.model.TabName(sp, t))
				}
				add(st.ID, sp.Name+" / "+strings.Join(names, ", "))
			}
			continue
		}
		for _, t := range sp.Tabs {
			if kind == api.KindTab {
				add(t.ID, sp.Name+" / "+v.model.TabName(sp, t))
				continue
			}
			if t.Kind != state.KindTerminal {
				continue
			}
			p := panes[t.Pane.ID]
			add(t.Pane.ID, strings.Join([]string{t.Pane.Name, p.Agent, p.Title}, " "))
		}
	}
}

// addAgents offers the pane of each agent, the names of both, and the id of an
// agent that only one pane has.
func addAgents(out *suggestions, agents []api.AgentInfo) {
	panes := map[string]int{}
	for _, a := range agents {
		panes[a.Agent]++
	}
	for _, a := range agents {
		description := a.Agent + " " + a.Status + " " + a.AgentName + " " + a.Name
		out.add(a.Short, description)
		out.add(string(a.Pane), description)
		out.add(a.AgentName, description)
		out.add(a.Name, description)
		if panes[a.Agent] == 1 {
			out.add(a.Agent, description)
		}
	}
}
