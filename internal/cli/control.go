package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/buildinfo"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// Exit codes of commands that wait besides 0, 1 and 2. For an agent
// ExitPaneEnded says that the agent ended.
const (
	ExitTimeout       = 3
	ExitPaneEnded     = 4
	ExitAgentBlocked  = 6 // it asks something
	ExitPromptStalled = 7 // the agent did not react to the prompt
)

// ExitMachine is the exit code when the machine of --machine cannot be reached or the connection breaks off.
const ExitMachine = 5

// Variables the server sets for the programs in a pane.
const (
	envSession = "QCREW_SESSION"
	envPane    = "QCREW_PANE_ID"
)

// ControlCommands are the first arguments that RunControl handles.
var ControlCommands = []string{"agent", "space", "stack", "tab", "pane", "worktree", "notification", "integration", "sentinel", "events", "leftover", "layout", "terminal", "api", "status",
	"doctor", "config", "skill", "completion", cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd}

const controlLong = `Control the spaces, stacks, tabs and panes of a running session.

A space is divided into stacks side by side. Each shows one of its tabs, and a tab has one pane, the
terminal. Splitting a pane opens a stack beside its own. 'qcrew tab open' makes a tab that shows the overview,
files or git of a space or a file instead. It has no pane, and commands for panes refuse it. A tab of
kind mirror shows the terminal of a pane in another space, which stays there and ends only there.
One of kind diff shows what is chosen in git of the interface that looks at it.

The session is the one of --session, else of QCREW_SESSION, else "default". A command never starts one.
With --machine it is one on that saved machine, by default the session saved with it. Paths are then
those of that machine and have to be absolute. Such a command never asks for a password. It ends with
exit code 5 if the machine cannot be reached.

Spaces, tabs and panes are named by their ID, such as pn_5, or by their short form, which counts
positions in the current order: w2 is the second space, w2:t1 its first tab and w2:p3 its third pane,
counted through all its tabs. Short forms change when things are moved or closed, IDs never do.

Inside a pane a missing target means the pane itself, or its tab or space, but never for close.

'qcrew skill' prints instructions for agents that control qcrew.`

// control is one run of a control command.
type control struct {
	stdin          io.Reader
	stdout, stderr io.Writer
	session        string // of --session
	afterDash      bool   // what is completed follows "--"
	machine        string // of --machine
	program        *cobracli.Program
}

// RunControl runs "qcrew <args>" for a command of ControlCommands and
// returns the exit code.
func RunControl(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	args = explainFlags(args)
	c := &control{stdin: stdin, stdout: stdout, stderr: stderr}
	root, err := c.tree()
	if err != nil {
		return fail(stderr, err)
	}
	// Cobra's ArgsLenAtDash cannot tell this while completing.
	c.afterDash = len(args) > 2 && slices.Contains(args[1:len(args)-1], "--")
	hideForeignFlags(root, args)
	code := c.program.Execute(args, stdout, stderr)
	if cmd, _, err := root.Find(args); err == nil {
		if _, hook := cmd.Annotations[hookCommand]; hook {
			return 0
		}
	}
	return code
}

// tree builds the commands of qcrew, also those that run without it, so that
// completion knows all of them.
func (c *control) tree() (*cobra.Command, error) {
	root := &cobra.Command{Use: "qcrew", Short: "agentic work in the terminal", Long: controlLong}
	root.PersistentFlags().StringVar(&c.session, "session", "", "session to control (default $QCREW_SESSION or default)")
	root.PersistentFlags().Func("machine", "name or ID of the saved `MACHINE` to run on (default this one)", func(name string) error {
		if name == "" { // mostly an empty variable of a script, whose command must not run here instead
			return errors.New("it is empty")
		}
		c.machine = name
		return nil
	})
	version := strings.ReplaceAll(buildinfo.Version, " ", "-")
	p, err := cobracli.New(root, cobracli.Options{Version: version})
	if err != nil {
		return nil, err
	}
	c.program = p
	if err := c.addCommands(root); err != nil {
		return nil, err
	}
	c.addOutsideCommands(root)
	root.SetOut(c.stdout) // the completion commands keep the writer they are made with
	c.addCompletion(root)
	return root, nil
}

// link is a connection to the server of a session.
type link struct {
	conn    *proto.Conn
	id      uint64
	session string
	machine string // "" for this one
}

func (c *control) sessionName() string {
	for _, name := range []string{c.session, os.Getenv(envSession)} {
		if name != "" {
			return name
		}
	}
	return session.Default
}

// open connects to the running server of the session, with capabilities if any.
func (c *control) open(capabilities ...string) (*link, error) {
	layout, err := store.Home()
	if err != nil {
		return nil, err
	}
	if c.machine != "" {
		return openFar(layout, c.machine, c.session, capabilities...)
	}
	s, err := session.Open(layout, c.sessionName())
	if err != nil {
		return nil, err
	}
	conn, err := s.Connect(capabilities...)
	if errors.Is(err, session.ErrUnknown) || errors.Is(err, session.ErrNotRunning) {
		return nil, fmt.Errorf("session %q is not running, start it with 'qcrew session attach %s'", s.Name(), s.Name())
	}
	if err != nil {
		return nil, err
	}
	return &link{conn: conn, session: s.Name()}, nil
}

func (l *link) close() { _ = l.conn.Close() }

// call runs a method and waits for its answer.
func (l *link) call(method string, params, result any) error {
	var raw json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return err
		}
		raw = b
	}
	l.id++
	if err := l.conn.Send(&proto.Message{Kind: proto.KindRequest, ID: l.id, Method: method, Params: raw}); err != nil {
		return l.broken(method, err)
	}
	for {
		in, err := l.conn.Recv()
		if err != nil {
			return l.broken(method, fmt.Errorf("the server closed the connection: %w", err))
		}
		m := in.Message
		if m == nil || m.Kind == proto.KindEvent || m.ID != l.id {
			continue
		}
		if m.Error != nil {
			// The text may quote what a program or a caller sent.
			return &proto.Error{Code: m.Error.Code, Message: visible(m.Error.Message, "")}
		}
		if result == nil {
			return nil
		}
		return json.Unmarshal(m.Result, result)
	}
}

// view is the state of the session, for lists and to find targets.
type view struct {
	api.State
	model *state.Session // for short forms and places
}

func (l *link) state() (view, error) {
	var v view
	err := l.call(api.MethodStateGet, nil, &v.State)
	v.model = &state.Session{Spaces: v.Spaces}
	return v, err
}

func (v view) has(kind api.Kind, id state.ID) bool {
	var err error
	switch kind {
	case api.KindSpace:
		_, err = v.model.FindSpace(id)
	case api.KindStack:
		_, err = v.model.FindStack(id)
	case api.KindTab:
		_, _, err = v.model.FindTab(id)
	default:
		_, _, err = v.model.FindPane(id)
	}
	return err == nil
}

// ownPane is the pane this command runs in, "" outside of the session. Its ID means nothing in another one, or on
// another machine.
func (l *link) ownPane() state.ID {
	if l.machine != "" || os.Getenv(envSession) != l.session {
		return ""
	}
	return state.ID(os.Getenv(envPane))
}

// target returns the ID that in means, which is a short form or an ID. Without
// in it is the pane the command runs in, or its tab, stack or space.
func (l *link) target(kind api.Kind, in string) (state.ID, error) {
	v, err := l.state()
	if err != nil {
		return "", err
	}
	if in != "" {
		id, err := v.model.Resolve(in)
		if kind == api.KindPane && err == nil {
			if _, _, err := v.model.FindPane(id); errors.Is(err, state.ErrInvalid) {
				return "", err // a tab without a terminal
			}
		}
		if err != nil || !v.has(kind, id) {
			return "", fmt.Errorf("no %s %q in session %q", kind, visible(in, ""), l.session)
		}
		return id, nil
	}
	pane := l.ownPane()
	if pane == "" {
		return "", cobracli.Syntax(fmt.Errorf("name the %s: this command does not run in a pane of session %q",
			kind, l.session))
	}
	sp, t, err := v.model.FindPane(pane)
	switch {
	case err != nil:
		return "", fmt.Errorf("the pane of this command (%s) is gone", visible(string(pane), ""))
	case kind == api.KindSpace:
		return sp.ID, nil
	case kind == api.KindTab:
		return t.ID, nil
	case kind == api.KindStack:
		return t.Stack, nil
	}
	return pane, nil
}
