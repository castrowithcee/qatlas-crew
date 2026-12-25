//go:build !windows && !darwin

package files

import (
	"errors"
	"os"
	"path"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

// keepAccessList does nothing: here the access list is an extended attribute.
func keepAccessList(_, _ *os.File) error { return nil }

// plainRights refuses a file with an access list or attributes, and one whose folder gives new files an access
// list. The labels under "security." are left to the system.
func plainRights(name string) error {
	names, err := pathAttributes(name)
	if err != nil {
		return ErrRights
	}
	for _, attr := range names {
		if !strings.HasPrefix(attr, "security.") {
			return ErrRights
		}
	}
	names, err = pathAttributes(path.Dir(name) + "/.")
	if err != nil || slices.Contains(names, "system.posix_acl_default") {
		return ErrRights
	}
	return nil
}

// pathAttributes lists the attributes of what name is, which needs no right to read it.
func pathAttributes(name string) ([]string, error) {
	buf := make([]byte, 64<<10) // the most a list can hold
	size, err := unix.Llistxattr(name, buf)
	if errors.Is(err, unix.ENOTSUP) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return strings.FieldsFunc(string(buf[:size]), func(r rune) bool { return r == 0 }), nil
}
