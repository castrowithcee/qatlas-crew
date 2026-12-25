package git

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// maxPaths is how many bytes of paths one command takes, since a host bounds the length of a line.
const maxPaths = 16 << 10

// alter starts a git that changes the index or the working tree, without hooks. Its text is the refusal of git.
func alter(ctx context.Context, root string, in io.Reader, args ...string) error {
	return alterWith(ctx, root, changeEnv, in, args...)
}

// alterWith is alter with the variables extra instead of changeEnv, for a command that has no paths of its own.
func alterWith(ctx context.Context, root string, extra []string, in io.Reader, args ...string) error {
	var said bytes.Buffer
	end, err := startOnce(ctx, job{dir: root, env: environment(slices.Concat(baseEnv, extra)...), in: in, out: io.Discard, err: &said, detach: true},
		slices.Concat([]string{"--no-pager"}, noHooks, args)...)
	if err != nil {
		return err
	}
	if end.code != 0 {
		return ended{end.code, said.String()}.refusal()
	}
	return nil
}

// onPaths runs git with args and the paths behind them, in several steps where they are many.
func onPaths(ctx context.Context, root string, paths []string, args ...string) error {
	for len(paths) > 0 {
		n, size := 0, 0
		for n < len(paths) && (n == 0 || size+len(paths[n]) <= maxPaths) {
			size += len(paths[n])
			n++
		}
		if err := alter(ctx, root, nil, slices.Concat(args, []string{"--"}, paths[:n])...); err != nil {
			return err
		}
		paths = paths[n:]
	}
	return nil
}

// both are the paths of changes, with the old ones where one changed its name on the side of kind.
func both(changes []Change, kind func(Change) Kind) []string {
	var out []string
	for _, c := range changes {
		out = append(out, c.Path)
		if c.From != "" && kind(c) == Renamed {
			out = append(out, c.From)
		}
	}
	return out
}

// Stage puts the state of the working tree into the next commit, as git add does. It also settles a conflict.
func Stage(ctx context.Context, root string, changes []Change) error {
	return onPaths(ctx, root, both(changes, func(c Change) Kind { return c.Tree }), "add", "--all")
}

// Unstage takes changes out of the next commit, as git reset does. The working tree stays as it is.
func Unstage(ctx context.Context, root string, changes []Change) error {
	return onPaths(ctx, root, both(changes, func(c Change) Kind { return c.Index }), "reset", "--quiet")
}

// The reasons Discard refuses a change.
var (
	// ErrKeeps is a change nothing can be put back for: a conflict or a submodule.
	ErrKeeps = errors.New("this change cannot be discarded")
	// ErrBlocked means that a folder took the place of the file, or something else that of a folder above it. Git would
	// delete that.
	ErrBlocked = errors.New("something else took the place of the file or its folder")
)

// CanDiscard reports whether Discard takes c.
func (c Change) CanDiscard() bool {
	return !c.Unmerged && !c.Submodule && (c.Untracked || c.Tree != Same && c.Tree != Renamed && c.Tree != Copied)
}

// Discard puts back what is staged, or takes an untracked file away. What the working tree holds goes to trash first,
// and nothing changes where that fails. trash gets an absolute path.
func Discard(ctx context.Context, root string, c Change, trash func(context.Context, string) error) error {
	if !c.CanDiscard() {
		return ErrKeeps
	}
	root = filepath.Clean(root)
	at := filepath.Join(root, filepath.FromSlash(c.Path))
	// Git would make way for the file, also where that deletes something.
	for dir := filepath.Dir(at); dir != root && dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		info, err := os.Lstat(dir)
		if err == nil && !info.IsDir() {
			return ErrBlocked
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	info, err := os.Lstat(at)
	switch {
	case err == nil && info.IsDir() && !c.Untracked:
		return ErrBlocked
	case err == nil:
		err = trash(ctx, at)
	case errors.Is(err, os.ErrNotExist):
		err = nil
	}
	if err != nil || c.Untracked {
		return err
	}
	return onPaths(ctx, root, []string{c.Path}, "checkout", "--quiet")
}

// Commit commits what is staged and returns how git sums the commit up. It runs the hooks of the repository and signs
// as in a shell, but nothing can ask a question of them. said gets what the hooks and git say on their error output,
// and may be nil.
func Commit(ctx context.Context, root, message string, said io.Writer) (string, error) {
	return commit(ctx, root, message, said)
}

// Amend is Commit that replaces the last commit, with what is staged added to it.
func Amend(ctx context.Context, root, message string, said io.Writer) (string, error) {
	return commit(ctx, root, message, said, "--amend")
}

func commit(ctx context.Context, root, message string, said io.Writer, options ...string) (string, error) {
	var out, errs bytes.Buffer
	j := job{dir: root, env: environment(slices.Concat(baseEnv, actEnv, changeEnv)...), in: strings.NewReader(message), out: &out, err: &errs, detach: true}
	if said != nil {
		j.err = io.MultiWriter(&errs, said)
	}
	end, err := startOnce(ctx, j, append([]string{"--no-pager", "-c", "core.fsmonitor=false", "commit", "--file=-"}, options...)...)
	switch {
	case err != nil:
		return "", err
	case end.code != 0:
		return "", ended{end.code, errs.String() + out.String()}.refusal()
	}
	return out.String(), nil
}
