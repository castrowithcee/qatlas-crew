package cli

import (
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime/debug"
	"syscall"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"
)

// WatchdogCommand is the command for RunWatchdog.
const WatchdogCommand = "terminal-watchdog"

// maxCrashText bounds what a crashed client leaves to print.
const maxCrashText = 1 << 20

// allWell is the last thing a client writes that has restored the terminal.
const allWell = "\x00"

// resetTerminal undoes what the user interface may have switched on: a frame
// that was not finished, keyboard protocols (9001 is that of Windows), mouse,
// focus and paste reports, character widths, cursor, colors and the alternate
// screen.
const resetTerminal = "\x1b[?2026l\x1b[>4m\x1b[<1u\x1b[?9001l" +
	"\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1006l\x1b[?1004l\x1b[?2004l" +
	"\x1b[?2027l\x1b[0 q\x1b[?25h\x1b[m\x1b[?1049l"

// watchdog is a process that puts the terminal in order if this one ends in a
// way that no code of it can handle: killed, or by a panic in a goroutine of a
// library.
type watchdog struct {
	cmd  *exec.Cmd
	pipe *os.File
}

// startWatchdog must run before the terminal changes. Without a watchdog, which
// it returns as nil, everything else works.
func startWatchdog() *watchdog {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	r, w, err := os.Pipe()
	if err != nil {
		return nil
	}
	defer r.Close()
	cmd := exec.Command(exe, WatchdogCommand)
	cmd.Stdin = r
	ready, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		_ = w.Close()
		return nil
	}
	// It has the state of the terminal now, or has ended without it.
	if _, err := ready.Read(make([]byte, 1)); err != nil {
		_ = w.Close()
		_ = cmd.Wait()
		return nil
	}
	_ = debug.SetCrashOutput(w, debug.CrashOptions{})
	return &watchdog{cmd: cmd, pipe: w}
}

// stop ends the watchdog after the terminal has been restored.
func (w *watchdog) stop() {
	if w == nil {
		return
	}
	_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
	_, _ = io.WriteString(w.pipe, allWell)
	_ = w.pipe.Close()
	_ = w.cmd.Wait()
}

// RunWatchdog is the watchdog process. Its standard input ends with the client.
func RunWatchdog() int {
	signal.Ignore(append(terminalSignals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)...)
	in, out, err := tea.OpenTTY()
	if err != nil {
		return 1
	}
	inState, err := term.GetState(in.Fd())
	if err != nil {
		return 1
	}
	outState, err := term.GetState(out.Fd())
	if err != nil {
		return 1
	}
	if _, err := os.Stdout.WriteString(allWell); err != nil {
		return 1
	}
	text, _ := io.ReadAll(io.LimitReader(os.Stdin, maxCrashText))
	if string(text) == allWell {
		return 0
	}
	_, _ = io.WriteString(out, resetTerminal)
	_ = term.Restore(out.Fd(), outState)
	_ = term.Restore(in.Fd(), inState)
	_, _ = out.Write(text)
	return 0
}
