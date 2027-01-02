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

// TransferWake is Wake for the files that are being copied.
func TransferWake() tea.Msg { return transferMsg{} }

// pump tells the program what wakes it until done.
func pump(p *tea.Program, clients, transfers, done <-chan struct{}) {
	for {
		select {
		case <-clients:
			p.Send(Wake())
		case <-transfers:
			p.Send(TransferWake())
		case <-done:
			return
		}
	}
}

// Run shows the user interface in the terminal of this process until the user
// detaches, a signal asks for the end or the client loses its session. It
// returns nil in the first two cases, ErrNoSpace after the last space has
// closed, and else what went wrong. The terminal is as before then.
func Run(m *Model) error {
	defer m.transfers.all.Close() // no connection of a transfer outlives the user interface
	defer m.previews.all.Close()  // no preview
	defer m.endAreas()            // no comparison
	defer m.hereNow.close()       // and no dialog of the system
	defer m.stopSnippetSync()     // and no transfer of snippets
	defer m.sessions.work.Wait()  // and no half of an action on a session
	side := m.side
	m.colors.profile = tui.DetectColorProfile(os.Stdout, os.Environ())
	m.colors.terminal.Palette = asksPalette()
	m.restyle()
	m.paths.left = leavesLinks(runtime.GOOS, os.Getenv("TERM_PROGRAM"), "")
	// As in herdr, a Windows console is not asked.
	m.cell.query, m.cell.window = runtime.GOOS != "windows", windowPixels
	if side.Alerts != nil {
		defer side.Alerts.System.Close()
	}
	asked := &queries{}
	options, closeInput, err := openInput(asked)
	if err != nil {
		return err
	}
	defer closeInput()
	defer m.restoreMouse(os.Stdout)
	out := m.useHost(os.Stdout)
	defer m.releaseHost()
	out.asked = asked
	p := newProgram(m, out, asked, options)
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
	go pump(p, m.wake(), m.transfers.all.Wake(), done)

	_, _ = io.WriteString(os.Stdout, saveTitle)
	err = runProgram(func() error {
		_, err := p.Run()
		return err
	})
	_, _ = io.WriteString(os.Stdout, restoreTitle)
	_, _ = io.WriteString(os.Stdout, appearance.Stop) // the terminal may be gone
	m.finishRepairs(os.Stdout)
	if err != nil {
		m.keepPrompts(m.prompts)
		return err
	}
	return m.err
}

func (m *Model) quit(err error) {
	if !m.done {
		m.done, m.err = true, err
		u := m.side.Updates
		updates := u != nil && u.Chosen != ""
		if updates {
			m.holdPrompts()
		}
		m.keepPrompts(m.prompts)
		if !updates { // the texts are in files now, and not with the next client
			m.endDrafts()
		}
	}
}
