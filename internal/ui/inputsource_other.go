//go:build !windows && !(darwin && cgo)

package ui

// switchASCIIInput does nothing on this system.
func switchASCIIInput() func() { return nil }
