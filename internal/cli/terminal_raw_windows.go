package cli

import (
	"io"
	"os"
	"time"

	"github.com/charmbracelet/x/term"
	"golang.org/x/sys/windows"
)

// sizePoll is how often the console is asked for its size: it sends no signal.
const sizePoll = 200 * time.Millisecond

// rawTerminal makes the console pass keys and escape sequences through and
// returns what undoes that.
func rawTerminal() (func(), error) {
	before, err := term.MakeRaw(os.Stdin.Fd())
	if err != nil {
		return nil, err
	}
	in, out := windows.Handle(os.Stdin.Fd()), windows.Handle(os.Stdout.Fd())
	var inMode, outMode uint32
	err = windows.GetConsoleMode(in, &inMode)
	if err == nil {
		err = windows.SetConsoleMode(in, inMode|windows.ENABLE_VIRTUAL_TERMINAL_INPUT)
	}
	if err == nil {
		err = windows.GetConsoleMode(out, &outMode)
	}
	if err == nil {
		err = windows.SetConsoleMode(out, outMode|windows.ENABLE_PROCESSED_OUTPUT|
			windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING|windows.DISABLE_NEWLINE_AUTO_RETURN)
	}
	if err != nil {
		_ = term.Restore(os.Stdin.Fd(), before)
		return nil, err
	}
	return func() {
		_ = windows.SetConsoleMode(out, outMode)
		_ = term.Restore(os.Stdin.Fd(), before)
	}, nil
}

type consoleText struct{}

// Read gives ctrl+z back, which Go takes for the end of the input.
func (consoleText) Read(b []byte) (int, error) {
	n, err := os.Stdin.Read(b)
	if n == 0 && err == io.EOF && len(b) > 0 {
		b[0] = 0x1a
		return 1, nil
	}
	return n, err
}

func terminalReader() io.Reader { return consoleText{} }

// watchSize gets a value when the size of the terminal may have changed.
func watchSize() (<-chan time.Time, func()) {
	ticker := time.NewTicker(sizePoll)
	return ticker.C, ticker.Stop
}
