//go:build !windows

package clipboard

func readWindows() ([]byte, error) { return nil, ErrNoImage }
