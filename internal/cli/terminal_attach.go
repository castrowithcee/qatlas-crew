package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	// attachModes switches to the alternate screen with bracketed paste and
	// reports of the mouse. resetTerminal undoes all of them.
	attachModes = "\x1b[?1049h\x1b[?2004h\x1b[?1000h\x1b[?1002h\x1b[?1006h"
	motionOn    = "\x1b[?1003h"
	motionOff   = "\x1b[?1003l\x1b[?1002h"
	// releaseTimeout is how long a detach waits for the server.
	releaseTimeout = 2 * time.Second
)

func (c *control) attachCommand(m api.Method, cmd *cobra.Command) {
	targetUse(cmd, m)
	cmd.Long = "Show the terminal of one pane in this terminal and type into it. The pane has the size of this\n" +
		"terminal until you detach with ctrl+b q. ctrl+b ctrl+b types ctrl+b."
	takeover := cmd.Flags().Bool("takeover", false, "take the pane from the client that has it")
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		s, err := c.terminalSession()
		if err != nil {
			return err
		}
		if err := refuseNested(s); err != nil {
			return err
		}
		if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
			return errors.New("a terminal can only be attached in a terminal, but input or output is redirected")
		}
		cols, rows, err := term.GetSize(os.Stdout.Fd())
		if err != nil {
			return fmt.Errorf("the size of the terminal is unknown: %w", err)
		}
		t, id, err := c.openTerminal(args[0], api.MethodTerminalAttach, func(id state.ID) any {
			return api.TerminalOpen{Pane: id, Takeover: *takeover, Cols: cols, Rows: rows}
		})
		if err != nil {
			return err
		}
		defer t.Close()
		err = showPane(t, api.Size{Cols: cols, Rows: rows})
		if c.machine != "" && errors.Is(err, client.ErrClosed) {
			return farError(err)
		}
		if err != nil {
			return err
		}
		fmt.Fprintf(c.stdout, "Detached from pane %s. It keeps running.\n", visible(string(id), ""))
		return nil
	}
}

// showPane puts the terminal of this process to the pane until it detaches,
// which returns nil. The terminal is as before then, also if this process is
// killed.
func showPane(t *client.Terminal, size api.Size) error {
	w := startWatchdog()
	defer w.stop()
	restore, err := rawTerminal()
	if err != nil {
		return fmt.Errorf("the terminal cannot be used: %w", err)
	}
	defer restore()
	defer func() { _, _ = io.WriteString(os.Stdout, resetTerminal) }()
	if _, err := io.WriteString(os.Stdout, attachModes); err != nil {
		return err
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(signals)
	done := make(chan struct{})
	defer close(done)
	var rows atomic.Int64
	rows.Store(int64(size.Rows))
	sizes := make(chan api.Size)
	go sendSizes(t, size, &rows, sizes, done)
	go sendKeys(t, &rows)
	return drawPane(t, &painter{cols: size.Cols, rows: size.Rows}, sizes, signals)
}

// sendKeys passes on what is typed. A terminal that is gone detaches.
func sendKeys(t *client.Terminal, rows *atomic.Int64) {
	in := terminalReader()
	var keys attachInput
	buf := make([]byte, readChunk)
	for {
		n, err := in.Read(buf)
		for _, step := range keys.feed(buf[:n], int(rows.Load())) {
			if step.method == "" {
				_ = t.Release()
				return
			}
			if t.Send(step.method, step.params) != nil {
				return
			}
		}
		if err != nil {
			_ = t.Release()
			return
		}
	}
}

// readChunk holds a mouse report or a short paste.
const readChunk = 32 << 10

// sendSizes tells the server and the painter about a new size.
func sendSizes(t *client.Terminal, size api.Size, rows *atomic.Int64, out chan<- api.Size, done <-chan struct{}) {
	changed, stop := watchSize()
	defer stop()
	for {
		select {
		case <-done:
			return
		case <-changed:
		}
		cols, lines, err := term.GetSize(os.Stdout.Fd())
		if err != nil || cols < 1 || lines < 1 || cols == size.Cols && lines == size.Rows {
			continue
		}
		size = api.Size{Cols: cols, Rows: lines}
		rows.Store(int64(lines))
		if t.Send(api.MethodTerminalResize, size) != nil {
			return
		}
		select {
		case out <- size:
		case <-done:
			return
		}
	}
}

// motionReports is whether the terminal reports a mouse without a button.
type motionReports bool

// follow returns what makes the terminal report what the program wants.
func (m *motionReports) follow(s *proto.Screen) []byte {
	now := motionReports(s.Status.Mouse == proto.MouseMotion)
	if now == *m {
		return nil
	}
	*m = now
	if now {
		return []byte(motionOn)
	}
	return []byte(motionOff)
}

// drawPane draws the pane until the connection, the pane or a signal ends it.
func drawPane(t *client.Terminal, p *painter, sizes <-chan api.Size, signals <-chan os.Signal) error {
	var motion motionReports
	var late <-chan time.Time
	draw := func() error {
		b, _ := p.paint()
		if p.screen == nil {
			return nil
		}
		b = append(motion.follow(p.screen), b...)
		if len(b) == 0 {
			return nil
		}
		_, err := os.Stdout.Write(b)
		return err
	}
	for {
		var err error
		select {
		case <-signals:
			// Release may wait for the server, which may wait for In to be read.
			go func() { _ = t.Release() }()
			late = time.After(releaseTimeout)
		case <-late:
			return nil
		case size := <-sizes:
			p.resize(size.Cols, size.Rows)
			err = draw()
		case in, ok := <-t.In():
			if !ok {
				return t.Err()
			}
			u, taken := t.Take(in)
			switch {
			case taken != nil:
				return taken
			case u.Screen != nil:
				p.screen = u.Screen
				err = draw()
			case u.Closed != "":
				return errors.New(visible(u.Closed, ""))
			case u.Released:
				return nil
			}
		}
		if err != nil {
			return err
		}
	}
}
