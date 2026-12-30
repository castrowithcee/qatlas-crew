//go:build !windows

package files

import (
	"errors"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

func (t *Tree) security(string) (fsys.Security, error) {
	return fsys.Security{}, errors.ErrUnsupported
}

func (t *Tree) setSecurity(string, fsys.Security, fsys.Security) error { return errors.ErrUnsupported }
