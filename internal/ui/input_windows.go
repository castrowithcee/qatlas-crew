package ui

import (
	"fmt"
	"os"
	"sync"

	tea "charm.land/bubbletea/v2"
	xwindows "github.com/charmbracelet/x/windows"
	"golang.org/x/sys/windows"
)

const (
	consoleRecords = 128
	// consolePoll is how long a read may block in milliseconds. Bubble Tea
	// cannot interrupt a read of this input, so it has to return on its own. It
	// is longer than the time an escape sequence may take to complete.
	consolePoll = 100
)

// console reads the keys of the terminal in place of Bubble Tea's own reader,
// which reports a press of Shift alone as Ctrl+Space. It has no Name, so Bubble
// Tea does not take it for standard input and replace it with that reader.
type console struct {
	handle windows.Handle

	mu    sync.Mutex
	input consoleInput
}

// openInput returns the options for reading the terminal and what to call at
// the end.
func openInput() ([]tea.ProgramOption, func(), error) {
	c := &console{handle: windows.Handle(os.Stdin.Fd())}
	var before uint32
	if err := windows.GetConsoleMode(c.handle, &before); err != nil {
		return nil, nil, fmt.Errorf("read the mode of the console: %w", err)
	}
	const mode = windows.ENABLE_VIRTUAL_TERMINAL_INPUT | windows.ENABLE_WINDOW_INPUT | windows.ENABLE_EXTENDED_FLAGS
	if err := windows.SetConsoleMode(c.handle, mode); err != nil {
		return nil, nil, fmt.Errorf("set the mode of the console: %w", err)
	}
	return []tea.ProgramOption{tea.WithInput(c)}, func() { _ = windows.SetConsoleMode(c.handle, before) }, nil
}

func (c *console) Fd() uintptr                 { return uintptr(c.handle) }
func (c *console) Write(b []byte) (int, error) { return os.Stdin.Write(b) }
func (c *console) Close() error                { return nil }

// Read returns no bytes and no error if there is no input for a while.
func (c *console) Read(b []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.input.out) == 0 {
		if err := c.fill(); err != nil {
			return 0, err
		}
	}
	n := copy(b, c.input.out)
	c.input.out = c.input.out[n:]
	return n, nil
}

func (c *console) fill() error {
	event, err := windows.WaitForSingleObject(c.handle, consolePoll)
	if err != nil {
		return fmt.Errorf("wait for console input: %w", err)
	}
	if event != windows.WAIT_OBJECT_0 {
		return nil
	}
	// The handle can be signaled without input, and reading would block then.
	var n uint32
	if err := xwindows.GetNumberOfConsoleInputEvents(c.handle, &n); err != nil {
		return fmt.Errorf("count console input: %w", err)
	}
	if n == 0 {
		windows.SleepEx(consolePoll/10, false)
		return nil
	}
	records := make([]xwindows.InputRecord, consoleRecords)
	if err := xwindows.ReadConsoleInput(c.handle, &records[0], consoleRecords, &n); err != nil {
		return fmt.Errorf("read console input: %w", err)
	}
	for _, r := range records[:n] {
		switch r.EventType {
		case xwindows.KEY_EVENT:
			if k := r.KeyEvent(); k.KeyDown {
				c.input.press(consoleKey{key: k.VirtualKeyCode, char: uint16(k.Char), state: k.ControlKeyState})
			}
		case xwindows.FOCUS_EVENT:
			c.input.focus(r.FocusEvent().SetFocus)
		case xwindows.WINDOW_BUFFER_SIZE_EVENT:
			size := r.WindowBufferSizeEvent().Size
			c.input.resize(int(size.X), int(size.Y))
		}
	}
	return nil
}
