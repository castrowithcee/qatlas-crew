package cli

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// hookTimeout is how long a report may hold up the hook of an agent.
const hookTimeout = 2 * time.Second

// hookCommand marks a command that hooks of agents run. It always exits with
// 0: an agent takes other codes of a hook for an error, or blocks on them.
const hookCommand = "hook"

func (c *control) reportCommand(m api.Method, cmd *cobra.Command) {
	cmd.Annotations = map[string]string{hookCommand: ""}
	cmd.Args = cobra.NoArgs
	cmd.Long = "Report the session of an agent. Integrations run it from a hook in the agent's pane, which\n" +
		"QCREW_PANE_ID and QCREW_SESSION name. It never starts a server, gives up after " + hookTimeout.String() + "\n" +
		"and always exits with 0; why a report was not delivered goes to standard error."
	values := map[string]func() any{}
	for _, f := range api.Fields(reflect.TypeOf(m.Args)) {
		if f.Name != m.Command.IDField {
			values[f.Name] = addFlag(cmd, m.Command, f)
		}
	}
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		params := map[string]any{}
		if err := collect(cmd, m.Command, values, params); err != nil {
			return err
		}
		pane, session := os.Getenv(envPane), os.Getenv(envSession)
		if pane == "" || session == "" {
			return errors.New("not in a pane: the report is dropped")
		}
		params[m.Command.IDField] = pane
		done := make(chan error, 1)
		go func() { done <- reportTo(session, m.Name, params) }()
		select {
		case err := <-done:
			return err
		case <-time.After(hookTimeout):
			return fmt.Errorf("no answer within %s", hookTimeout)
		}
	}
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
