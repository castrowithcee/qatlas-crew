package ui

import (
	"fmt"
	"os"
	"sync"
	"time"
	"unicode/utf16"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	xwindows "github.com/charmbracelet/x/windows"
	"golang.org/x/sys/windows"
)

const (
	consoleRecords = 128
	// consolePoll is how long a read may block in milliseconds. Bubble Tea
	// cannot interrupt a read of this input, so it has to return on its own. It
	// is longer than the time an escape sequence may take to complete.
	consolePoll = 100
	// consoleHold is how long the next record of a sequence may take, as in
	// Bubble Tea.
	consoleHold = 50
)

// readable is not needed here: the console read returns by itself, which lets
// answerHold give up.
func readable(uintptr, time.Duration) bool { return false }

// console reads the keys of the terminal in place of Bubble Tea's own reader,
// which reports a press of Shift alone as Ctrl+Space. It has no Name, so Bubble
// Tea does not take it for standard input and replace it with that reader.
type console struct {
	handle windows.Handle

	mu    sync.Mutex
	input consoleInput
	hold  *answerHold
	ready []byte // whole sequences to be read
}

// openInput returns the options for reading the terminal and what to call at
// the end.
func openInput(asked *queries) ([]tea.ProgramOption, func(), error) {
	c := &console{handle: windows.Handle(os.Stdin.Fd()), hold: newAnswerHold(asked)}
	c.input = consoleInput{base: baseChar, open: func() bool { return asked.open(time.Now()) }}
	var before uint32
	if err := windows.GetConsoleMode(c.handle, &before); err != nil {
		return nil, nil, fmt.Errorf("read the mode of the console: %w", err)
	}
	const mode = windows.ENABLE_VIRTUAL_TERMINAL_INPUT | windows.ENABLE_WINDOW_INPUT | windows.ENABLE_EXTENDED_FLAGS
	if err := windows.SetConsoleMode(c.handle, mode); err != nil {
		return nil, nil, fmt.Errorf("set the mode of the console: %w", err)
	}
	leave := enterWin32Input()
	return []tea.ProgramOption{tea.WithInput(c), tea.WithFilter(consoleFilter)}, func() {
		leave()
		_ = windows.SetConsoleMode(c.handle, before)
		// The release of the last key may be there as characters, which a shell
		// would take for typed.
		_ = windows.FlushConsoleInputBuffer(c.handle)
	}, nil
}

// enterWin32Input asks the console for complete key records and returns what
// ends that. In VT input mode it reports only what a key writes otherwise, not
// its release and scan code.
func enterWin32Input() func() {
	out := windows.Handle(os.Stdout.Fd())
	var before uint32
	if windows.GetConsoleMode(out, &before) != nil ||
		windows.SetConsoleMode(out, before|windows.ENABLE_PROCESSED_OUTPUT|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) != nil {
		return func() {} // the keys still arrive, with less detail
	}
	_, _ = os.Stdout.WriteString(ansi.SetModeWin32Input)
	return func() {
		_, _ = os.Stdout.WriteString(ansi.ResetModeWin32Input)
		_ = windows.SetConsoleMode(out, before)
	}
}

// baseChar returns what a key types without modifiers on the layout of the
// window in front, 0 if nothing. For a dead key that is its accent.
func baseChar(key, scan uint16) rune {
	const keepState = 0x4 // leaves an accent that waits for its letter alone
	thread, _ := windows.GetWindowThreadProcessId(windows.GetForegroundWindow(), nil)
	var held [256]byte
	var out [2]uint16
	n := windows.ToUnicodeEx(uint32(key), uint32(scan), &held[0], &out[0], int32(len(out)), keepState,
		windows.GetKeyboardLayout(thread))
	if r := rune(out[0]); (n == 1 || n < 0) && r > ' ' && !utf16.IsSurrogate(r) {
		return r
	}
	return 0
}

func (c *console) Fd() uintptr                 { return uintptr(c.handle) }
func (c *console) Write(b []byte) (int, error) { return os.Stdin.Write(b) }
func (c *console) Close() error                { return nil }

// Read returns no bytes and no error if there is no input for a while.
func (c *console) Read(b []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.ready) == 0 {
		if err := c.fill(); err != nil {
			return 0, err
		}
		c.ready = c.hold.feed(c.input.out) // also gives up on what has waited too long
		c.input.out = nil
	}
	n := copy(b, c.ready)
	c.ready = c.ready[n:]
	return n, nil
}

func (c *console) fill() error {
	timeout := uint32(consolePoll)
	if c.input.waiting() {
		timeout = consoleHold
	}
	event, err := windows.WaitForSingleObject(c.handle, timeout)
	if err != nil {
		return fmt.Errorf("wait for console input: %w", err)
	}
	if event != windows.WAIT_OBJECT_0 {
		c.input.flush()
		return nil
	}
	// The handle can be signaled without input, and reading would block then.
	var n uint32
	if err := xwindows.GetNumberOfConsoleInputEvents(c.handle, &n); err != nil {
		return fmt.Errorf("count console input: %w", err)
	}
	if n == 0 {
		windows.SleepEx(consolePoll/10, false)
		c.input.flush()
		return nil
	}
	records := make([]xwindows.InputRecord, consoleRecords)
	if err := xwindows.ReadConsoleInput(c.handle, &records[0], consoleRecords, &n); err != nil {
		return fmt.Errorf("read console input: %w", err)
	}
	for _, r := range records[:n] {
		switch r.EventType {
		case xwindows.KEY_EVENT:
			k := r.KeyEvent()
			c.input.record(consoleKey{
				key: k.VirtualKeyCode, scan: k.VirtualScanCode, char: uint16(k.Char),
				down: k.KeyDown, state: k.ControlKeyState, repeat: k.RepeatCount,
			})
		case xwindows.FOCUS_EVENT:
			c.input.focus(r.FocusEvent().SetFocus)
		case xwindows.WINDOW_BUFFER_SIZE_EVENT:
			size := r.WindowBufferSizeEvent().Size
			c.input.resize(int(size.X), int(size.Y))
		}
	}
	return nil
}
