package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/x/term"

	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// outer is the terminal a client of these tests runs in: a pseudoterminal and
// an emulator that reads it, answers the client's queries and holds the screen.
type outer struct {
	t    *testing.T
	term pty.Terminal
	emu  *vt.Emulator

	mu      sync.Mutex
	raw     []byte
	changed chan struct{} // closed and replaced with every output
	done    chan struct{} // closed when the output has ended
}

// openSession runs `qcrew session attach` in a new terminal of the given size.
func openSession(t *testing.T, cols, rows uint16) *outer {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := shortDir(t)
	emu, err := vt.New(cols, rows)
	if err != nil {
		t.Fatal(err)
	}
	// A bundled ConPTY stays loaded in this process and would keep the home of
	// the test from being removed. The client and its server still use it.
	t.Setenv("QCREW_CONPTY_DIR", "none")
	proc, err := pty.Start(pty.Options{
		Command: []string{exe, "test-attach", filepath.Join(dir, "pid")},
		Dir:     dir,
		Size:    pty.Size{Cols: cols, Rows: rows},
		// The panes start the shell the server finds here, without a profile of
		// the user.
		Env: []string{
			"SHELL=/bin/sh", "APPDATA=" + dir, "LOCALAPPDATA=" + dir, "POWERSHELL_UPDATECHECK=Off",
			"POWERSHELL_TELEMETRY_OPTOUT=1", "QCREW_CONPTY_DIR=", envInPane + "=",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	o := &outer{t: t, term: proc, emu: emu, changed: make(chan struct{}), done: make(chan struct{})}
	go o.read()
	t.Cleanup(func() {
		_ = proc.Kill()
		<-o.done
		emu.Close()
	})
	return o
}

func (o *outer) read() {
	defer close(o.done)
	buf := make([]byte, 64<<10)
	for {
		n, err := o.term.Read(buf)
		if n > 0 {
			out := o.emu.Write(buf[:n])
			if len(out.Replies) > 0 {
				_, _ = o.term.Write(out.Replies)
			}
			o.mu.Lock()
			o.raw = append(o.raw, buf[:n]...)
			close(o.changed)
			o.changed = make(chan struct{})
			o.mu.Unlock()
		}
		if err != nil {
			return
		}
	}
}

func (o *outer) send(input string) {
	o.t.Helper()
	if _, err := io.WriteString(o.term, input); err != nil {
		o.t.Fatal(err)
	}
}

// text returns the screen as text without the spaces at the end of lines. It is
// far cheaper than lines, which reads each cell: a look after each output must
// not hold up the output that follows.
func (o *outer) text() string {
	o.t.Helper()
	text, err := o.emu.Text(false, false)
	if err != nil {
		o.t.Fatal(err)
	}
	return text
}

// lines returns the screen as text, a line for each row.
func (o *outer) lines() []string {
	o.t.Helper()
	return screenLines(o.t, o.emu)
}

func screenLines(t *testing.T, emu *vt.Emulator) []string {
	t.Helper()
	s, err := emu.Screen()
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(s.Lines))
	for y, line := range s.Lines {
		var b strings.Builder
		for _, c := range line {
			switch {
			case c.Width == 0:
			case c.Text == "":
				b.WriteByte(' ')
			default:
				b.WriteString(c.Text)
			}
		}
		out[y] = b.String()
	}
	return out
}

// wait blocks until the screen satisfies ok.
func (o *outer) wait(what string, ok func(screen string) bool) {
	o.t.Helper()
	limit := time.NewTimer(deadline)
	defer limit.Stop()
	for {
		o.mu.Lock()
		changed := o.changed
		o.mu.Unlock()
		screen := o.text()
		if ok(screen) {
			return
		}
		select {
		case <-changed:
		case <-o.done:
			o.fail(what, screen)
		case <-limit.C:
			o.fail(what, screen)
		}
	}
}

func (o *outer) fail(what, screen string) {
	o.t.Helper()
	o.mu.Lock()
	tail := o.raw[max(len(o.raw)-2000, 0):]
	o.mu.Unlock()
	o.t.Fatalf("waiting for %s:\n%s\nlast output: %q", what, screen, tail)
}

func (o *outer) waitText(text string) {
	o.t.Helper()
	o.wait(strconv.Quote(text), func(screen string) bool { return strings.Contains(screen, text) })
}

// detachKeys open the list of actions and pick "Detach" in it.
const detachKeys = "\x02detach\r"

// detach leaves the session with the keys and waits for the end of the client.
func (o *outer) detach() {
	o.t.Helper()
	o.send(detachKeys)
	ended := make(chan pty.Result, 1)
	go func() {
		r, _ := o.term.Wait()
		ended <- r
	}()
	select {
	case r := <-ended:
		if r.ExitCode != 0 {
			o.t.Errorf("the client ended with %+v", r)
		}
	case <-time.After(deadline):
		o.fail("the end of the client", o.text())
	}
}

// The programs below run in a pane: each is the test binary itself.

func rawInput() error {
	_, err := term.MakeRaw(os.Stdin.Fd())
	return err
}

// input calls fn with what arrives, until the terminal ends or the lifetime is
// over.
func input(fn func([]byte) error) error {
	time.AfterFunc(lifetime, func() { os.Exit(1) })
	buf := make([]byte, 4<<10)
	for {
		n, err := os.Stdin.Read(buf)
		if n > 0 {
			if err := fn(buf[:n]); err != nil {
				return err
			}
		}
		if err != nil {
			return nil
		}
	}
}

// playEcho answers each input with a numbered line.
func playEcho() error {
	runtime.UnlockOSThread() // a stand-in for a program that does not link internal/ui
	if err := rawInput(); err != nil {
		return err
	}
	fmt.Print("echo up\r\n")
	n := 0
	return input(func(b []byte) error {
		for range b {
			n++
			fmt.Printf("\r\nkey %d.", n)
		}
		return nil
	})
}

// playFlood writes without end.
func playFlood() error {
	runtime.UnlockOSThread() // a stand-in for a program that does not link internal/ui
	time.AfterFunc(lifetime, func() { os.Exit(1) })
	for i := 0; ; i++ {
		if _, err := fmt.Printf("flood %d %s\r\n", i, strings.Repeat("#", i%40)); err != nil {
			return nil
		}
	}
}

// playRecording waits for "g", writes the recording to its terminal and its
// size beside the log, and then logs what arrives. "!" makes it ring and write.
func playRecording(recording, log string) error {
	if err := rawInput(); err != nil {
		return err
	}
	out, err := os.OpenFile(log, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	started := false
	return input(func(b []byte) error {
		if !started {
			started = true
			return replay(recording, log+".size")
		}
		if strings.Contains(string(b), "!") {
			fmt.Print("\a\x1b]0;shout\a\x1b[1;1Hshout-done\x1b[28;1H")
		}
		_, err := out.Write(b)
		return err
	})
}

func replay(recording, sizeFile string) error {
	b, err := os.ReadFile(recording)
	if err != nil {
		return err
	}
	width, height, err := term.GetSize(os.Stdout.Fd())
	if err != nil {
		return err
	}
	if _, err := os.Stdout.Write(b); err != nil {
		return err
	}
	size, err := json.Marshal([2]int{width, height})
	if err != nil {
		return err
	}
	return os.WriteFile(sizeFile, size, 0o600)
}
