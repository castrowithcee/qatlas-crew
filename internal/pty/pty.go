// Package pty describes a pseudoterminal that runs a program. Callers do not
// know the operating system or which process holds the terminal.
package pty

import "io"

// Size is the terminal size in character cells.
type Size struct {
	Cols, Rows uint16
}

// Options describe the program to start.
type Options struct {
	Command []string // program and arguments
	Dir     string   // working directory, empty for the caller's
	Env     []string // KEY=value entries
	Size    Size
}

// Result is how the program ended.
type Result struct {
	ExitCode int
	// Signal is the terminating signal number, 0 if none.
	Signal int
}

// Terminal is a started program with its pseudoterminal.
type Terminal interface {
	// Read returns program output, Write sends input.
	io.ReadWriter
	// Resize changes the terminal size.
	Resize(Size) error
	// Kill ends the program and all of its child processes.
	Kill() error
	// Wait blocks until the program has ended.
	Wait() (Result, error)
}

// Starter starts a program in a new pseudoterminal.
type Starter interface {
	Start(Options) (Terminal, error)
}
