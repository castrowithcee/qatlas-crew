// Package pty describes a pseudoterminal that runs a program. Callers do not
// know the operating system or which process holds the terminal.
//
// Everything that does not depend on the operating system lives in files
// without build tags (this file, env.go, input.go, shell.go, start.go) so
// that every platform implementation shares one contract. Platform files
// only implement the native start.
package pty

import (
	"errors"
	"io"
	"math"
	"time"
)

// Errors shared by all implementations.
var (
	// ErrClosed is returned by Write and Resize once the program has ended
	// or Kill has run.
	ErrClosed = errors.New("pty: terminal closed")
	// ErrInputFull is returned by Write when the input queue is full. The
	// input is dropped and nothing blocks: output keeps flowing.
	ErrInputFull = errors.New("pty: input queue full")
	// ErrNoForeground is returned by Foreground when no foreground program
	// can be determined.
	ErrNoForeground = errors.New("pty: no foreground program")
	// ErrUnsupported is returned by Start on platforms without an
	// implementation.
	ErrUnsupported = errors.New("pty: not supported on this platform")
)

const (
	// InputQueueSize is the number of Write calls the input queue holds.
	InputQueueSize = 1024
	// InputQueueBytes is the number of bytes the input queue holds.
	InputQueueBytes = 4 << 20
	// KillStages is the number of steps Kill goes through: hangup,
	// terminate, kill.
	KillStages = 3
	// KillStageTimeout is how long each stage waits for the processes of
	// the session to end before the next stage starts.
	KillStageTimeout = 250 * time.Millisecond
	// DefaultCols and DefaultRows are used when Options.Size is zero.
	DefaultCols, DefaultRows = 80, 24
)

// DefaultCellWidth and DefaultCellHeight are the cell size in pixels while none
// is known. They and Pixels follow herdr, see THIRD_PARTY_NOTICES.md.
const DefaultCellWidth, DefaultCellHeight = 8, 16

// Size is the terminal size in character cells, and the size of a cell in
// pixels, zero if unknown.
type Size struct {
	Cols, Rows            uint16
	CellWidth, CellHeight uint16
}

// WithCell returns s with cells of w by h pixels, the default ones if either is
// not positive.
func (s Size) WithCell(w, h int) Size {
	if w <= 0 || h <= 0 {
		w, h = DefaultCellWidth, DefaultCellHeight
	}
	s.CellWidth, s.CellHeight = uint16(min(w, math.MaxUint16)), uint16(min(h, math.MaxUint16))
	return s
}

// Cell returns the size of a cell in pixels.
func (s Size) Cell() (w, h uint16) {
	s = s.WithCell(int(s.CellWidth), int(s.CellHeight))
	return s.CellWidth, s.CellHeight
}

// Pixels returns the size of the terminal in pixels, cut to what fits.
func (s Size) Pixels() (w, h uint16) {
	cw, ch := s.Cell()
	return uint16(min(uint32(s.Cols)*uint32(cw), math.MaxUint16)), uint16(min(uint32(s.Rows)*uint32(ch), math.MaxUint16))
}

// Options describe the program to start.
type Options struct {
	// Command is the program and its arguments. Empty means the default
	// shell, see DefaultCommand and ConfiguredShell.
	Command []string
	Dir     string // working directory, empty for the caller's
	// Env holds KEY=value entries added on top of the environment the
	// program gets from BuildEnv: they win over the defaults set there and
	// are never removed.
	Env  []string
	Size Size // zero means DefaultCols x DefaultRows
	// Version is the value of TERM_PROGRAM_VERSION, omitted when empty.
	Version string
}

// Result is how the program ended.
type Result struct {
	// ExitCode is the exit status, or -1 if a signal ended the program.
	ExitCode int
	// Signal is the terminating signal number, 0 if none.
	Signal int
}

// Process is a program with its arguments, as the operating system shows it.
type Process struct {
	// Name is the base name of the program without a login-shell dash. On
	// Windows it has no .exe extension.
	Name string
	// Args is the full argument vector including the program itself.
	Args []string
	// Own is true for the program the terminal was started with.
	Own bool
	// ID is zero if the system does not tell, and in what Others returns.
	ID ProcessID
}

// ProcessID tells a process apart from a later one that reuses its pid.
type ProcessID struct {
	PID   int    `json:"pid"`
	Start uint64 `json:"start"` // when it began, in a unit of the system
}

// Place is where in its terminal a process runs, empty if unknown.
type Place string

// The places.
const (
	// Gone is a process that has ended. One that shares the job of the program
	// the terminal was started with counts as gone too: nothing tells it apart
	// from that job.
	Gone  Place = "gone"
	Front Place = "front" // in the foreground job
	// Behind is a job behind the foreground, such as one stopped with ctrl+z.
	Behind Place = "behind"
)

// maxJob bounds the programs ForegroundJob looks at.
const maxJob = 64

// Terminal is a started program with its pseudoterminal. All methods are
// safe for concurrent use.
type Terminal interface {
	// Read returns program output. After the program has ended and its
	// output is drained, and after Kill, it returns io.EOF. Descendants
	// that keep the terminal open can delay io.EOF until Kill.
	io.Reader
	// Write sends input without blocking: the bytes go to a queue of
	// InputQueueSize entries and InputQueueBytes bytes, delivered in order.
	// With a full queue it
	// returns 0 and ErrInputFull. After the program has ended or Kill has
	// run it returns 0 and ErrClosed.
	io.Writer
	// Resize changes the terminal size. Zero columns or rows are an error.
	// After the program has ended or Kill has run it returns ErrClosed.
	Resize(Size) error
	// Foreground returns the program in the foreground of the terminal.
	// If none can be determined, including after the program has ended, it
	// returns ErrNoForeground.
	Foreground() (Process, error)
	// ForegroundJob returns the same program, followed by the others that run in
	// the foreground with it, parents first. On Windows these are only programs
	// it started. It costs more than Foreground and sees at most maxJob programs.
	ForegroundJob() ([]Process, error)
	// Place finds a process that Foreground or ForegroundJob returned before.
	// It fails if that cannot be told, including after the program has ended.
	Place(ProcessID) (Place, error)
	// Others returns the live programs of the terminal apart from the one it
	// was started with, such as the background jobs of a shell. A program
	// whose arguments cannot be read has no Name. It fails if the programs
	// cannot be listed, including after the program has ended.
	Others() ([]Process, error)
	// Dir returns the current directory of the program in the foreground, else
	// of the one the terminal was started with, "" if unknown or after it has
	// ended. On Windows it is always the latter.
	Dir() string
	// Kill ends the program and all processes of its session in KillStages
	// stages (hangup, terminate, kill), each KillStageTimeout long, and
	// releases the terminal. It returns when none is left. It is safe to
	// call more than once and after the program has ended, and then still
	// ends remaining processes of the session. Callers call it when they no
	// longer need the terminal, even after a natural end.
	Kill() error
	// Wait blocks until the program has ended and returns how. After Kill
	// the result carries the signal that ended the program (ExitCode -1).
	// Every call returns the same result.
	Wait() (Result, error)
}

// Starter starts a program in a new pseudoterminal.
type Starter interface {
	Start(Options) (Terminal, error)
}
