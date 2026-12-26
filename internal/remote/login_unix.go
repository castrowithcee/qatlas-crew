//go:build unix

package remote

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/charmbracelet/x/term"

	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

// ownJob runs the login as a job of its own: what it leaves behind is then in the background, so the end of the
// terminal does not hang it up, while ssh still asks in that terminal.
const ownJob = `set -m; "$@"; exit $?`

// lastOutput bounds the wait for what is left to show, as what the login leaves behind may hold the terminal open.
const lastOutput = 200 * time.Millisecond

// RunLogin is LoginCommand: it runs command in a pseudoterminal and passes this one through to it. Nothing that
// passes is read, kept or logged. A signal to end it ends everything in that terminal.
func RunLogin(command []string, stderr io.Writer) int {
	if len(command) == 0 {
		fmt.Fprintln(stderr, "usage: qcrew "+LoginCommand+" COMMAND...")
		return 2
	}
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, syscall.SIGHUP, syscall.SIGTERM, syscall.SIGWINCH)
	defer signal.Stop(signals)
	t, err := pty.Start(pty.Options{Command: append([]string{"/bin/sh", "-c", ownJob, "sh"}, command...), Size: ownSize()})
	if err != nil {
		fmt.Fprintln(stderr, "qcrew:", err)
		return 1
	}
	if before, err := term.MakeRaw(os.Stdin.Fd()); err == nil {
		defer func() { _ = term.Restore(os.Stdin.Fd(), before) }()
	}
	go func() { _, _ = io.Copy(t, os.Stdin) }()
	shown := make(chan struct{})
	go func() {
		defer close(shown)
		_, _ = io.Copy(os.Stdout, t)
	}()
	ended := make(chan pty.Result, 1)
	go func() {
		res, _ := t.Wait()
		ended <- res
	}()
	for {
		select {
		case sig := <-signals:
			if sig == syscall.SIGWINCH {
				_ = t.Resize(ownSize())
				continue
			}
			_ = t.Kill()
			return 128 + int(sig.(syscall.Signal))
		case res := <-ended:
			select {
			case <-shown:
			case <-time.After(lastOutput):
			}
			if res.Signal != 0 {
				return 128 + res.Signal
			}
			return res.ExitCode
		}
	}
}

// ownSize is the size of this terminal, zero for the default one.
func ownSize() pty.Size {
	cols, rows, err := term.GetSize(os.Stdin.Fd())
	if err != nil {
		return pty.Size{}
	}
	return pty.Size{Cols: uint16(cols), Rows: uint16(rows)}
}
