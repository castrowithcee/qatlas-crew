//go:build !windows

package files

import (
	"cmp"
	"context"
	"runtime"
	"slices"

	"github.com/castrowithcee/qatlas-kit/fileops"
)

// Accounts are the names of the users and groups of this machine, as far as it tells: root first, then those of
// people, then those of the system.
func Accounts(ctx context.Context) (users, groups []string, err error) {
	files, err := device()
	if err != nil {
		return nil, nil, err
	}
	all := fileops.ReadAccounts(ctx, files)
	first := 1000
	if runtime.GOOS == "darwin" {
		first = 500
	}
	return peopleFirst(all.Users, first), peopleFirst(all.Groups, first), ctx.Err()
}

// peopleFirst names root, then the accounts from the number first on, then the rest. The kit has them by name.
func peopleFirst(all []fileops.Account, first int) []string {
	rank := func(a fileops.Account) int {
		switch {
		case a.ID == 0:
			return 0
		case a.ID >= first && a.ID < 65534: // 65534 is nobody
			return 1
		}
		return 2
	}
	slices.SortStableFunc(all, func(a, b fileops.Account) int { return cmp.Compare(rank(a), rank(b)) })
	var out []string
	for _, a := range all {
		out = append(out, a.Name)
	}
	return out
}
