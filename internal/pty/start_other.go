//go:build !unix

package pty

// startNative has no implementation here yet.
func startNative(Options) (Terminal, error) { return nil, ErrUnsupported }
