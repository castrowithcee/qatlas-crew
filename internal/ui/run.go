package ui

import (
	"io"
	"os"
	"os/signal"
	"runtime"
	"syscall"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/colorprofile"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/ui/appearance"
)

// framesPerSecond keeps the way from a key to its echo short. The server sends
// at most half as many.
const framesPerSecond = 120

// programOptions let every color through: those of programs must arrive as they
// were set, whatever COLORTERM and NO_COLOR say. The canvas reduces the colors
// of qcrew itself.
func programOptions() []tea.ProgramOption {
	return []tea.ProgramOption{
		tea.WithoutSignalHandler(), tea.WithFPS(framesPerSecond), tea.WithColorProfile(colorprofile.TrueColor),
	}
}

// Wake is the message Run sends the model when the client has something to take
// in. Tests of an area send it themselves.
func Wake() tea.Msg { return wakeMsg{} }

// Run shows the user interface in the terminal of this process until the user
// detaches, a signal asks for the end or the client loses its session. It
// returns nil in the first two cases, ErrNoSpace after the last space has
// closed, and else what went wrong. The terminal is as before then. room is
// what the client was attached with, the PaneRoom next to side. areas are offered
// on the right of the tab row.
func Run(c *client.Client, room api.Size, side *Sidebar, areas ...Area) error {
	m := NewModel(c, room, side, areas...)
	m.colors.profile = tui.DetectColorProfile(os.Stdout, os.Environ())
	m.colors.terminal.Palette = asksPalette()
	m.restyle()
	// As in herdr, a Windows console is not asked.
	m.cell.query, m.cell.window = runtime.GOOS != "windows", windowPixels
	if side.Alerts != nil {
		defer side.Alerts.System.Close()
	}
	options, closeInput, err := openInput()
	if err != nil {
		return err
	}
	defer closeInput()
	defer m.restoreMouse(os.Stdout)
	out := m.useHost(os.Stdout)
	defer m.releaseHost()
	options = append(options, programOptions()...)
	options = append(options, tea.WithOutput(out))
	p := tea.NewProgram(m, options...)
	done := make(chan struct{})
	defer close(done)

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(signals)
	go func() {
		select {
		case <-signals:
			signal.Stop(signals) // the next one ends even a program that hangs
			p.Send(quitMsg{})
		case <-done:
		}
	}()
	go func() {
		for {
			select {
			case <-c.Wake():
				p.Send(Wake())
			case <-done:
				return
			}
		}
	}()

	_, _ = io.WriteString(os.Stdout, saveTitle)
	err = runProgram(func() error {
		_, err := p.Run()
		return err
	})
	_, _ = io.WriteString(os.Stdout, restoreTitle)
	_, _ = io.WriteString(os.Stdout, appearance.Stop) // the terminal may be gone
	if err != nil {
		m.keepPrompt()
		return err
	}
	return m.err
}
