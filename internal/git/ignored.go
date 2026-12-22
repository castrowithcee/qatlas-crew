package git

import (
	"context"
	"strings"
)

// Ignored returns what git ignores in the working tree root, relative to it. A folder that is ignored as a whole
// stands for all below it and ends with a slash.
func Ignored(ctx context.Context, root string) ([]string, error) {
	out, err := run(ctx, root, nil, "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory")
	if err != nil {
		return nil, err
	}
	return strings.FieldsFunc(out, func(r rune) bool { return r == 0 }), nil
}
