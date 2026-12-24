package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"time"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// maxInput bounds what is read from standard input, so that it fits a frame.
const maxInput = 1 << 20

// withPane connects and finds the pane that the arguments mean.
func (c *control) withPane(args []string, fn func(*link, state.ID) error) error {
	l, err := c.open()
	if err != nil {
		return err
	}
	defer l.close()
	in := ""
	if len(args) > 0 {
		in = args[0]
	}
	pane, err := l.target(api.KindPane, in)
	if err != nil {
		return err
	}
	return fn(l, pane)
}

func (c *control) sendCommand(m api.Method, cmd *cobra.Command) {
	targetUse(cmd, m, "TEXT")
	cmd.Long = "Send text to the program of a pane, as it is. Without TEXT it is read from standard input.\n" +
		"The first argument is always the pane."
	enter := cmd.Flags().Bool("enter", false, "press Enter after the text")
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		text, err := c.sendText(args, *enter)
		if err != nil {
			return err
		}
		return c.withPane(args, func(l *link, pane state.ID) error {
			return l.call(api.MethodPaneInput, api.PaneInput{Pane: pane, Data: text}, nil)
		})
	}
}

func (c *control) pasteCommand(m api.Method, cmd *cobra.Command) {
	targetUse(cmd, m, "TEXT")
	cmd.Long = "Paste text into a pane, bracketed if its program asked for that, so that line breaks do not\n" +
		"run anything. Without TEXT it is read from standard input. The first argument is always the pane."
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		text, err := c.sendText(args, false)
		if err != nil {
			return err
		}
		return c.withPane(args, func(l *link, pane state.ID) error {
			return l.call(api.MethodPanePaste, api.PanePaste{Pane: pane, Text: string(text)}, nil)
		})
	}
}

// focusCommand focuses a pane, or with --direction the one next to it.
func (c *control) focusCommand(m api.Method, cmd *cobra.Command) {
	targetUse(cmd, m)
	cmd.Short = "Focus a pane, or the one next to it, in the view"
	direction := cmd.Flags().String("direction", "", "focus the neighbor of the pane: left, right, up or down")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if !cmd.Flags().Changed("direction") {
			return c.run(m, map[string]any{}, args)
		}
		spec := &api.Command{Choices: map[string][]string{"direction": {api.Left, api.Right, api.Up, api.Down}}}
		if err := checkChoice(spec, "direction", *direction); err != nil {
			return err
		}
		return c.withPane(args, func(l *link, pane state.ID) error {
			p := api.PaneDirection{Pane: pane, Direction: *direction}
			return l.call(api.MethodPaneFocusDirection, p, nil)
		})
	}
}

func (c *control) sendText(args []string, enter bool) ([]byte, error) {
	var text []byte
	switch {
	case len(args) > 1:
		text = []byte(args[1])
	case isTerminal(c.stdin):
		if !enter {
			return nil, cobracli.Syntax(errors.New("give TEXT or text on standard input"))
		}
	default:
		b, err := io.ReadAll(io.LimitReader(c.stdin, maxInput+1))
		if err != nil {
			return nil, err
		}
		if len(b) > maxInput {
			return nil, fmt.Errorf("standard input is longer than %d bytes", maxInput)
		}
		text = b
	}
	if enter {
		text = append(text, '\r')
	}
	return text, nil
}

func isTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

func (c *control) readCommand(m api.Method, cmd *cobra.Command) {
	targetUse(cmd, m)
	values := map[string]func() any{}
	for _, f := range api.Fields(reflect.TypeOf(m.Args)) {
		if f.Name != m.Command.IDField {
			values[f.Name] = addFlag(cmd, m.Command, f)
		}
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		params := map[string]any{}
		for name, value := range values {
			if cmd.Flags().Changed(flagName(name)) {
				v := value()
				if err := checkChoice(m.Command, name, v); err != nil {
					return err
				}
				params[name] = v
			}
		}
		return c.withPane(args, func(l *link, pane state.ID) error {
			params[m.Command.IDField] = pane
			var res api.PaneText
			if err := l.call(api.MethodPaneRead, params, &res); err != nil {
				return err
			}
			return c.writeText(res)
		})
	}
}

// writeText writes the text of a pane, for people without anything around it.
func (c *control) writeText(res api.PaneText) error {
	if c.program.Format() != output.FormatTable {
		return c.writeObject(reflect.ValueOf(res))
	}
	if res.Truncated {
		fmt.Fprintln(c.stderr, "qcrew: the beginning of the text was cut")
	}
	if res.Text == "" {
		return nil
	}
	_, err := fmt.Fprintln(c.stdout, visible(res.Text, "\n\t"))
	return err
}

func (c *control) waitCommand(m api.Method, cmd *cobra.Command) {
	targetUse(cmd, m)
	cmd.Long = "Wait for a line of output that contains --text or matches --regex. Without --after it searches\n" +
		"everything printed since a command last sent input to the pane or created it.\n\n" +
		"Exit codes: 0 found, 1 failure or output was lost, 2 wrong usage, 3 timeout, 4 the pane ended."
	var p api.PaneWait
	flags := cmd.Flags()
	flags.StringVar(&p.Text, "text", "", "wait for a line that contains this text")
	flags.StringVar(&p.Regex, "regex", "", "wait for a line that matches this RE2 expression")
	timeout := flags.Duration("timeout", 0, "give up after this time, such as 30s or 5m")
	after := flags.Uint64("after", 0, "search only output after this position")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if (p.Text == "") == (p.Regex == "") {
			return cobracli.Syntax(errors.New("give one of --text and --regex"))
		}
		if flags.Changed("after") {
			p.After = after
		}
		if flags.Changed("timeout") {
			if *timeout < time.Millisecond {
				return cobracli.Syntax(errors.New("--timeout is at least 1ms"))
			}
			p.TimeoutMS = timeout.Milliseconds()
		}
		return c.withPane(args, func(l *link, pane state.ID) error {
			p.Pane = pane
			var res api.PaneMatch
			if err := l.call(api.MethodPaneWait, p, &res); err != nil {
				return waitError(err)
			}
			return c.writeMatch(res)
		})
	}
}

// waitError gives the ends of a wait that a script tells apart their own codes.
func waitError(err error) error {
	var refused *proto.Error
	if !errors.As(err, &refused) {
		return err
	}
	code := 0
	switch refused.Code {
	case api.CodeTimeout:
		code = ExitTimeout
	case api.CodePaneEnded, api.CodeNotFound: // the pane was there a moment ago
		code = ExitPaneEnded
	default:
		return err
	}
	return exitWithCode(code, err)
}

func exitWithCode(code int, err error) error {
	exit, xerr := cobracli.NewExit(code, err)
	if xerr != nil {
		return xerr
	}
	return exit
}

func (c *control) writeMatch(res api.PaneMatch) error {
	if c.program.Format() != output.FormatTable {
		if err := c.writeObject(reflect.ValueOf(res)); err != nil {
			return err
		}
	} else if res.Matched {
		if _, err := fmt.Fprintln(c.stdout, visible(res.Line, "\t")); err != nil {
			return err
		}
	}
	if !res.Matched {
		return fmt.Errorf("no match: output was dropped before it could be searched, go on with --after %d", res.Position)
	}
	return nil
}
