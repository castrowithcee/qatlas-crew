package cli

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/agent/integration"
	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// hookTimeout is how long a report may hold up the hook of an agent.
const hookTimeout = 2 * time.Second

// hookCommand marks a command that hooks of agents run. It always exits with
// 0: an agent takes other codes of a hook for an error, or blocks on them.
const hookCommand = "hook"

func (c *control) reportCommand(m api.Method, cmd *cobra.Command) {
	cmd.Annotations = map[string]string{hookCommand: ""}
	cmd.Long = "Report the session of an agent. Integrations run it from a hook in the agent's pane, which\n" +
		"QCREW_PANE_ID and QCREW_SESSION name. It never starts a server, gives up after " + hookTimeout.String() + "\n" +
		"(later for devin, whose sessions it may have to list) and always exits with 0; why a report\n" +
		"was not delivered goes to standard error.\n" +
		"With --hook it takes the report from what the hook passes on standard input, and no other flags."
	values := map[string]func() any{}
	for _, f := range api.Fields(reflect.TypeOf(m.Args)) {
		if f.Name != m.Command.IDField {
			values[f.Name] = addFlag(cmd, m.Command, f)
		}
	}
	var hook string
	cmd.Flags().StringVar(&hook, "hook", "", "report what the hook of this agent, an integration id, passes on standard input")
	// The hook input and its argument carry what the required flags would.
	// Required flags are checked after the arguments.
	cmd.Args = func(cmd *cobra.Command, args []string) error {
		for _, name := range m.Command.Required {
			if hook != "" {
				delete(cmd.Flags().Lookup(flagName(name)).Annotations, cobra.BashCompOneRequiredFlag)
			}
		}
		if hook != "" {
			return cobra.MaximumNArgs(1)(cmd, args)
		}
		return cobra.NoArgs(cmd, args)
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		params := map[string]any{}
		if hook == "" {
			if err := collect(cmd, m.Args, m.Command, values, params); err != nil {
				return err
			}
		}
		pane, session, err := c.reportingPane()
		if err != nil {
			return err
		}
		params[m.Command.IDField] = pane
		limit := hookTimeout
		if hook == "devin" {
			limit += integration.DevinListTimeout
		}
		done := make(chan error, 1)
		go func() {
			if hook != "" && !c.hookParams(hook, strings.Join(args, ""), params) {
				done <- nil // not for reporting
				return
			}
			done <- reportTo(session, m.Name, params)
		}()
		select {
		case err := <-done:
			return err
		case <-time.After(limit):
			return fmt.Errorf("no answer within %s", limit)
		}
	}
}

// reportingPane is the pane whose agent reports, and its session.
func (c *control) reportingPane() (pane, session string, err error) {
	pane, session = os.Getenv(envPane), os.Getenv(envSession)
	switch {
	case c.machine != "":
		err = errors.New("an agent reports only to the machine it runs on, leave out --machine")
	case pane == "" || session == "":
		err = errors.New("not in a pane: the report is dropped")
	}
	return pane, session, err
}

// hookParams puts the report of the hook of agent into params. The number is
// the time in nanoseconds.
func (c *control) hookParams(agent, action string, params map[string]any) bool {
	h, ok := integration.ReadHook(agent, action, c.stdin, os.LookupEnv)
	if !ok {
		return false
	}
	params["source"], params["agent_name"] = "qcrew:"+agent, agent
	params["seq"] = uint64(time.Now().UnixNano())
	params["session_id"], params["start"], params["state"] = h.SessionID, h.Start, h.State
	return true
}

// reportTo calls the method on the running server of the session of the pane.
func reportTo(session, method string, params map[string]any) error {
	l, err := (&control{session: session}).open()
	if err != nil {
		return err
	}
	defer l.close()
	return l.call(method, params, nil)
}
