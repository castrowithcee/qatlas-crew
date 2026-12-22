//go:build !windows && !darwin

package files

import "os"

// keepAccessList does nothing: here the access list is an extended attribute.
func keepAccessList(_, _ *os.File) error { return nil }
