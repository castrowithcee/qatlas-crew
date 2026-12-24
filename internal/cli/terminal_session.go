// The JSON lines of "terminal session" follow herdr
// (src/client/terminal_sessions.rs), Copyright herdr contributors, licensed
// under the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package cli

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// maxControlLine holds the largest paste in base64.
const maxControlLine = 4 << 20

func (c *control) observeCommand(m api.Method, cmd *cobra.Command) {
	targetUse(cmd, m)
	cmd.Long = "Print the terminal of a pane as JSON lines: terminal.frame with the screen as escape\n" +
		"sequences in base64, and terminal.closed at the end. The pane does not change and takes no input."
	size := sizeFlags(cmd)
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		at, err := size()
		if err != nil {
			return err
		}
		t, _, err := c.openTerminal(args[0], api.MethodTerminalObserve,
			func(id state.ID) any { return api.Target{ID: id} })
		if err != nil {
			return err
		}
		defer t.Close()
		return c.stream(t, at, nil)
	}
}

func (c *control) controlCommand(m api.Method, cmd *cobra.Command) {
	targetUse(cmd, m)
	cmd.Long = "Control the terminal of a pane. Prints what \"terminal session observe\" prints and reads JSON lines\n" +
		"from stdin: terminal.input, terminal.resize, terminal.scroll, terminal.mouse and terminal.release.\n" +
		"The pane has the given size while it is controlled. The end of stdin releases it."
	size := sizeFlags(cmd)
	takeover := cmd.Flags().Bool("takeover", false, "take the pane from the client that has it")
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		at, err := size()
		if err != nil {
			return err
		}
		t, _, err := c.openTerminal(args[0], api.MethodTerminalControl, func(id state.ID) any {
			return api.TerminalOpen{Pane: id, Takeover: *takeover, Cols: at.Cols, Rows: at.Rows}
		})
		if err != nil {
			return err
		}
		done := make(chan struct{})
		defer close(done)
		defer t.Close()
		events := make(chan controlEvent)
		go c.readControl(t, events, done)
		return c.stream(t, at, events)
	}
}

// controlEvent is what reading stdin tells the output.
type controlEvent struct {
	note string
	size *api.Size
}

// readControl sends what stdin says until it ends or releases the pane.
func (c *control) readControl(t *client.Terminal, events chan<- controlEvent, done <-chan struct{}) {
	tell := func(e controlEvent) {
		select {
		case events <- e:
		case <-done:
		}
	}
	lines := bufio.NewScanner(c.stdin)
	lines.Buffer(nil, maxControlLine)
	for lines.Scan() {
		if strings.TrimSpace(lines.Text()) == "" {
			continue
		}
		method, params, err := controlRequest(lines.Bytes())
		if err != nil {
			tell(controlEvent{note: err.Error()})
			continue
		}
		if method == api.MethodTerminalRelease {
			break
		}
		if size, ok := params.(api.Size); ok {
			tell(controlEvent{size: &size})
		}
		if method != "" && t.Send(method, params) != nil {
			return
		}
	}
	if err := lines.Err(); err != nil {
		tell(controlEvent{note: err.Error()})
	}
	_ = t.Release()
}

// stream prints the frames of a terminal until it ends.
func (c *control) stream(t *client.Terminal, size api.Size, events <-chan controlEvent) error {
	p := &painter{cols: size.Cols, rows: size.Rows}
	seq := 0
	out := json.NewEncoder(c.stdout)
	frame := func() error {
		b, full := p.paint()
		if b == nil {
			return nil
		}
		seq++
		return out.Encode(terminalFrame{
			Type: "terminal.frame", Seq: seq, Encoding: "ansi", Width: p.cols, Height: p.rows, Full: full, Bytes: b,
		})
	}
	closed := func(reason string) error {
		return out.Encode(terminalClosed{Type: "terminal.closed", Reason: reason})
	}
	for {
		var err error
		select {
		case e := <-events:
			if e.size != nil {
				p.resize(e.size.Cols, e.size.Rows)
				err = frame()
			} else {
				fmt.Fprintf(c.stderr, "qcrew: terminal session control input ignored: %s\n", visible(e.note, ""))
			}
		case in, ok := <-t.In():
			if !ok {
				return closed("the server closed the connection")
			}
			u, taken := t.Take(in)
			switch {
			case taken != nil:
				return taken
			case u.Screen != nil:
				p.screen = u.Screen
				err = frame()
			case u.Closed != "":
				return closed(u.Closed)
			case u.Released:
				return closed("detached")
			case u.Refused != "":
				fmt.Fprintf(c.stderr, "qcrew: terminal session control input ignored: %s\n", visible(u.Refused, ""))
			}
		}
		if err != nil {
			return err
		}
	}
}

type terminalFrame struct {
	Type     string `json:"type"`
	Seq      int    `json:"seq"`
	Encoding string `json:"encoding"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Full     bool   `json:"full"`
	Bytes    []byte `json:"bytes"`
}

type terminalClosed struct {
	Type   string `json:"type"`
	Reason string `json:"reason"`
}

// controlInput is one line of stdin, with the fields of all types.
type controlInput struct {
	Type       string  `json:"type"`
	Text       *string `json:"text"`
	Bytes      *string `json:"bytes"`
	Cols       int     `json:"cols"`
	Rows       int     `json:"rows"`
	CellWidth  int     `json:"cell_width_px"`
	CellHeight int     `json:"cell_height_px"`
	Direction  string  `json:"direction"`
	Lines      int     `json:"lines"`
	Source     string  `json:"source"`
	Action     string  `json:"action"`
	Button     string  `json:"button"`
	Column     *int    `json:"column"`
	Row        *int    `json:"row"`
	Modifiers  uint8   `json:"modifiers"`
}

// controlRequest returns the request a line asks for, none for input without
// content.
func controlRequest(line []byte) (string, any, error) {
	var in controlInput
	if err := json.Unmarshal(line, &in); err != nil {
		return "", nil, fmt.Errorf("invalid json command: %w", err)
	}
	switch in.Type {
	case api.MethodTerminalInput:
		return in.input()
	case api.MethodTerminalResize:
		if in.Cols <= 0 || in.Rows <= 0 {
			return "", nil, errors.New("terminal.resize cols and rows must be greater than 0")
		}
		return in.Type, api.Size{Cols: in.Cols, Rows: in.Rows,
			Cell: state.Cell{Width: in.CellWidth, Height: in.CellHeight}}, nil
	case api.MethodTerminalScroll:
		return in.scroll()
	case api.MethodTerminalMouse:
		return in.mouse()
	case api.MethodTerminalRelease:
		return in.Type, nil, nil
	}
	return "", nil, fmt.Errorf("invalid json command: unknown type %q", in.Type)
}

func (in controlInput) input() (string, any, error) {
	var data []byte
	switch {
	case in.Text != nil && in.Bytes != nil:
		return "", nil, errors.New("terminal.input accepts text or bytes, not both")
	case in.Text != nil:
		data = []byte(*in.Text)
	case in.Bytes != nil:
		b, err := base64.StdEncoding.DecodeString(*in.Bytes)
		if err != nil {
			return "", nil, fmt.Errorf("invalid terminal.input bytes: %w", err)
		}
		data = b
	}
	if len(data) == 0 {
		return "", nil, nil
	}
	return in.Type, api.TerminalInput{Data: data}, nil
}

func (in controlInput) scroll() (string, any, error) {
	switch {
	case in.Lines <= 0:
		return "", nil, errors.New("terminal.scroll lines must be greater than 0")
	case in.Direction != api.Up && in.Direction != api.Down:
		return "", nil, errors.New("terminal.scroll direction is up or down")
	case in.Source != "" && in.Source != api.ScrollWheel && in.Source != api.ScrollPageKey:
		return "", nil, errors.New("terminal.scroll source is wheel or page_key")
	}
	out := api.TerminalScroll{Direction: in.Direction, Lines: in.Lines, Source: in.Source, Mods: api.Mods(in.Modifiers)}
	if in.Column != nil {
		out.Col = *in.Column
	}
	if in.Row != nil {
		out.Row = *in.Row
	}
	return in.Type, out, nil
}

func (in controlInput) mouse() (string, any, error) {
	actions := map[string]api.MouseAction{
		"down": api.MousePress, "up": api.MouseRelease, "drag": api.MouseMotion, "move": api.MouseMotion,
	}
	buttons := map[string]api.MouseButton{
		"": api.ButtonLeft, "left": api.ButtonLeft, "right": api.ButtonRight, "middle": api.ButtonMiddle,
	}
	action, ok := actions[in.Action]
	button, known := buttons[in.Button]
	if !ok || !known || in.Column == nil || in.Row == nil {
		return "", nil, errors.New("terminal.mouse needs action (down, up, drag or move), column and row")
	}
	if in.Action == "move" {
		button = api.ButtonNone
	}
	return in.Type, api.TerminalMouse{
		Action: action, Button: button, Col: *in.Column, Row: *in.Row, Mods: api.Mods(in.Modifiers),
	}, nil
}
