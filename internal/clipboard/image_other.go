//go:build !windows

package clipboard

func readWindows() ([]byte, error) { return nil, ErrNoImage }

func readWindowsText() string { return "" }

func writeWindowsText(string) {}
