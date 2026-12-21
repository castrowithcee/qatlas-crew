//go:build !unix && !windows

package pty

// startNative has no implementation here.
func startNative(Options) (Terminal, error) { return nil, ErrUnsupported }
