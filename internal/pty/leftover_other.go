//go:build !linux && !darwin && !windows

package pty

func findLeftovers(string, map[string][]ProcessID) ([]Leftover, error) { return nil, ErrUnsupported }
