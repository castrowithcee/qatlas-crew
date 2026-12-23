package git

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
)

// Kind says how a file differs, in the letters of git.
type Kind byte

// The kinds of a difference.
const (
	Same     Kind = 0
	Modified Kind = 'M'
	// Retyped is a file that became a link, or the other way round.
	Retyped Kind = 'T'
	Added   Kind = 'A'
	Deleted Kind = 'D'
	Renamed Kind = 'R'
	Copied  Kind = 'C'
)

// Change is a path of a repository that is not as in the last commit.
type Change struct {
	// Path is relative to the root of the working tree. That of an untracked repository inside it ends with a slash.
	Path string
	// From is the path a renamed or copied file had.
	From string
	// Index is what the next commit changes, and Tree what the working tree changes beyond that.
	Index, Tree Kind
	// Untracked files are in no commit and not staged.
	Untracked bool
	// Unmerged files wait for someone to resolve a conflict.
	Unmerged bool
	// Submodule says that the path is a repository of its own.
	Submodule bool
}

// Staged reports whether the next commit holds something of c, and Open whether something is left to stage.
func (c Change) Staged() bool { return c.Index != Same }

// Open reports whether something of c is left to stage.
func (c Change) Open() bool { return c.Tree != Same || c.Untracked || c.Unmerged }

// Work is how a repository stands.
type Work struct {
	// Branch is the branch, or the short commit where none is checked out.
	Branch   string
	Detached bool
	// Commit is the last one, empty before the first.
	Commit string
	// Upstream is the branch on the remote, empty for none. Ahead and Behind count the commits only one side has.
	Upstream      string
	Ahead, Behind int
	// Merging says that the next commit ends a merge.
	Merging bool
	Changes []Change
	// compared says that git could count Ahead and Behind, which it cannot without an upstream that exists.
	compared bool
}

// Status asks for everything that is not committed in the working tree root. It changes nothing and runs
// nothing of the repository.
func Status(ctx context.Context, root string) (Work, error) {
	w, _, err := status(ctx, root)
	if err != nil {
		return Work{}, err
	}
	_, err = run(ctx, root, nil, "rev-parse", "--quiet", "--verify", "MERGE_HEAD")
	var none *Error
	if err != nil && !errors.As(err, &none) {
		return Work{}, err
	}
	w.Merging = err == nil
	return w, nil
}

// status is Status without the merge. It also returns the settings that keep git from running filters.
func status(ctx context.Context, root string) (Work, []string, error) {
	settings, err := noFilters(ctx, root)
	if err != nil {
		return Work{}, nil, err
	}
	out, err := run(ctx, root, settings, "status", "--porcelain=v2", "-z", "--branch", "--ahead-behind", "--find-renames",
		"--untracked-files=all", "--ignore-submodules=dirty")
	if err != nil {
		return Work{}, nil, err
	}
	return parseWork(out), settings, nil
}

func parseWork(out string) Work {
	var w Work
	records := strings.Split(out, "\x00")
	for i := 0; i < len(records); i++ {
		kind, rest, _ := strings.Cut(records[i], " ")
		switch kind {
		case "#":
			w.header(rest)
		case "1":
			if f := strings.SplitN(rest, " ", 8); len(f) == 8 {
				w.Changes = append(w.Changes, change(f, f[7]))
			}
		case "2":
			// The old path is a record of its own.
			if f := strings.SplitN(rest, " ", 9); len(f) == 9 && i+1 < len(records) {
				c := change(f, f[8])
				i++
				c.From = records[i]
				w.Changes = append(w.Changes, c)
			}
		case "u":
			if f := strings.SplitN(rest, " ", 10); len(f) == 10 {
				w.Changes = append(w.Changes, Change{Path: f[9], Unmerged: true, Submodule: f[1] != "N..."})
			}
		case "?":
			w.Changes = append(w.Changes, Change{Path: rest, Untracked: true})
		}
	}
	// No branch can have this name.
	if w.Branch == "(detached)" {
		w.Branch, w.Detached = w.Commit[:min(len(w.Commit), 8)], true
	}
	slices.SortStableFunc(w.Changes, func(a, b Change) int { return strings.Compare(a.Path, b.Path) })
	return w
}

func (w *Work) header(text string) {
	switch key, value, _ := strings.Cut(text, " "); key {
	case "branch.oid":
		if value != "(initial)" {
			w.Commit = value
		}
	case "branch.head":
		w.Branch = value
	case "branch.upstream":
		w.Upstream = value
	case "branch.ab":
		ahead, behind, _ := strings.Cut(value, " ")
		w.Ahead, _ = strconv.Atoi(strings.TrimPrefix(ahead, "+"))
		w.Behind, _ = strconv.Atoi(strings.TrimPrefix(behind, "-"))
		w.compared = true
	}
}

// change reads the fields of a record: the two states and then what says whether it is a submodule.
func change(f []string, path string) Change {
	kind := func(b byte) Kind {
		if b == '.' {
			return Same
		}
		return Kind(b)
	}
	c := Change{Path: path, Submodule: f[1] != "N..."}
	if len(f[0]) == 2 {
		c.Index, c.Tree = kind(f[0][0]), kind(f[0][1])
	}
	return c
}

// Head is the branch of the working tree root, or the short commit where none is checked out.
func Head(ctx context.Context, root string) (string, error) {
	out, err := run(ctx, root, nil, "symbolic-ref", "--short", "HEAD")
	var refused *Error
	if errors.As(err, &refused) {
		out, err = run(ctx, root, nil, "rev-parse", "--short=8", "HEAD")
	}
	return strings.TrimSpace(out), err
}
