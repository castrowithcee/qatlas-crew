//go:build !(darwin && cgo)

package ui

// runProgram runs the program of the user interface.
func runProgram(program func() error) error { return program() }
