package files

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// The calls for the rights that Windows keeps. They work only on entries of the folder.

// Security implements fsys.FS.
func (a *Access) Security(ctx context.Context, name string) (fsys.Security, error) {
	return look(ctx, a, fsys.OpSecurity, name, a.tree.security, func(_ context.Context, name string) (fsys.Security, error) {
		return fsys.Security{}, refusal(fsys.OpSecurity, name, errors.ErrUnsupported)
	})
}

// SetSecurity implements fsys.FS.
func (a *Access) SetSecurity(ctx context.Context, name string, was, now fsys.Security) error {
	return a.change(ctx, fsys.OpSetSecurity, name, func(rel string) error {
		err := a.tree.setSecurity(rel, was, now)
		if errors.Is(err, ErrSince) {
			return sinceError(fsys.OpSetSecurity, name)
		}
		return err
	}, func() error { return refusal(fsys.OpSetSecurity, name, errors.ErrUnsupported) })
}

// Identity implements fsys.FS.
func (a *Access) Identity(ctx context.Context) (fsys.Identity, error) { return a.files.Identity(ctx) }

// Accounts implements fsys.FS.
func (a *Access) Accounts(ctx context.Context, asked []string) ([]fsys.Account, error) {
	return a.files.Accounts(ctx, asked)
}
