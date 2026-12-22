package git

import (
	"context"
	"errors"
	"strings"
)

// Tracking is where the head of a working tree is.
type Tracking struct {
	// Branch is the branch, or the short commit where none is checked out.
	Branch   string
	Detached bool
	// Ahead and Behind count the commits only the branch or only its upstream has.
	Ahead, Behind int
}

// Track tells where the head of the working tree root is, without looking at its files.
func Track(ctx context.Context, root string) (Tracking, error) {
	out, err := run(ctx, root, nil, "symbolic-ref", "--quiet", "HEAD")
	var refused *Error
	if errors.As(err, &refused) && refused.code == 1 {
		out, err = run(ctx, root, nil, "rev-parse", "--short=8", "HEAD")
		return Tracking{Branch: strings.TrimSpace(out), Detached: true}, err
	}
	if err != nil {
		return Tracking{}, err
	}
	ref := strings.TrimSpace(out)
	out, err = run(ctx, root, nil, "for-each-ref", "--format=%(upstream:track,nobracket)", ref)
	if err != nil {
		return Tracking{}, err
	}
	t := Tracking{Branch: strings.TrimPrefix(ref, heads)}
	t.Ahead, t.Behind, _ = track(strings.TrimSpace(out))
	return t, nil
}
