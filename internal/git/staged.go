package git

import (
	"context"
	"errors"
	"strings"
)

// Staged is what the next commit changes against the last one: a record with the modes and hashes for every path.
func Staged(ctx context.Context, root string) (map[string]string, error) {
	out, err := run(ctx, root, nil, "diff", "--cached", "--raw", "--no-renames", "--abbrev=64", "--ignore-submodules=dirty", "-z")
	if err != nil {
		return nil, err
	}
	all := map[string]string{}
	records := strings.Split(out, "\x00")
	for i := 0; i+1 < len(records); i += 2 {
		all[records[i+1]] = records[i]
	}
	return all, nil
}

// LastCommit returns the message of the last commit and whether a remote branch holds it, as far as this repository
// knows.
func LastCommit(ctx context.Context, root string) (id, message string, published bool, err error) {
	out, err := run(ctx, root, nil, "log", "-1", "--no-show-signature", "--encoding=UTF-8", "--format=%H%x00%B")
	if err != nil {
		var refused *Error
		if errors.As(err, &refused) {
			err = &Error{Text: "there is no commit yet", code: refused.code}
		}
		return "", "", false, err
	}
	id, message, _ = strings.Cut(out, "\x00")
	on, err := run(ctx, root, nil, "for-each-ref", "--count=1", "--contains="+id, "--format=%(refname)", "refs/remotes")
	return id, strings.TrimRight(message, "\n"), strings.TrimSpace(on) != "", err
}
