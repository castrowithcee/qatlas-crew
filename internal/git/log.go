package git

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
)

// LogEntry is a commit of the history.
type LogEntry struct {
	ID string
	// Parent is the commit before it, the first one for a merge, and empty for a commit without one.
	Parent string
	Merge  bool
	Author string
	When   time.Time
	// Refs are the branches and tags on it, as git lists them, and Remotes those of them that are branches of a remote.
	Refs    string
	Remotes []string
	// Subject is the first paragraph of the message in one line, and Body what follows.
	Subject, Body string
}

// logFields ends each field and each commit with a NUL, which no part of a commit can hold.
const logFields = "--format=%H%x00%P%x00%an%x00%at%x00%D%x00%s%x00%b"

// Log returns at most n commits that lead to from, the newest first, without the first skip ones. An empty from is the
// commit that is checked out, and there is none before the first. With a path only the commits that change it count;
// renames are not followed. It changes nothing and runs nothing of the repository.
func Log(ctx context.Context, root, from, path string, skip, n int) ([]LogEntry, error) {
	if from == "" {
		from = "HEAD"
		_, err := run(ctx, root, nil, "rev-parse", "--quiet", "--verify", "HEAD")
		var unborn *Error
		if errors.As(err, &unborn) && unborn.code == 1 {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
	}
	// A setting can ask for signatures, which a program of the configuration checks.
	args := []string{"log", "-z", "--no-show-signature", "--decorate=full", "--encoding=UTF-8", "--max-count=" + strconv.Itoa(n),
		"--skip=" + strconv.Itoa(skip), logFields, "--end-of-options", from, "--"}
	if path != "" {
		args = append(args, path)
	}
	out, err := run(ctx, root, nil, args...)
	if err != nil {
		return nil, err
	}
	const fields = 7
	f := strings.Split(out, "\x00")
	var all []LogEntry
	for ; len(f) >= fields; f = f[fields:] {
		parent, others, _ := strings.Cut(f[1], " ")
		seconds, _ := strconv.ParseInt(f[3], 10, 64)
		refs, remotes := shortRefs(f[4])
		all = append(all, LogEntry{ID: f[0], Parent: parent, Merge: others != "", Author: f[2], When: time.Unix(seconds, 0),
			Refs: refs, Remotes: remotes, Subject: f[5], Body: strings.TrimSpace(f[6])})
	}
	return all, nil
}

// shortRefs takes the names of refs in full, which alone tell a remote apart, and returns them as git shortens them.
func shortRefs(full string) (refs string, remotes []string) {
	if full == "" {
		return "", nil
	}
	all := strings.Split(full, ", ")
	for i, ref := range all {
		mark := ""
		for _, m := range []string{"HEAD -> ", "tag: "} {
			if name, ok := strings.CutPrefix(ref, m); ok {
				mark, ref = m, name
			}
		}
		if name, ok := strings.CutPrefix(ref, "refs/remotes/"); ok {
			ref = name
			remotes = append(remotes, name)
		} else if name, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
			ref = name
		} else if name, ok := strings.CutPrefix(ref, "refs/tags/"); ok {
			ref = name
		}
		all[i] = mark + ref
	}
	return strings.Join(all, ", "), remotes
}

// Count returns the number of commits that lead to the one checked out. There must be one.
func Count(ctx context.Context, root string) (int, error) {
	out, err := run(ctx, root, nil, "rev-list", "--count", "HEAD", "--")
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(out))
}

// Weekly returns how many commits that lead to the one checked out were made in each of the weeks before now, the
// oldest week first. There must be a commit.
func Weekly(ctx context.Context, root string, now time.Time, weeks int) ([]int, error) {
	const week = 7 * 24 * time.Hour
	// shortcut: only the newest 20000 commits of the time count, raise it if a repository is that busy.
	out, err := run(ctx, root, nil, "log", "--no-show-signature", "--max-count=20000", "--format=%ct",
		"--since="+now.Add(-time.Duration(weeks)*week).UTC().Format(time.RFC3339), "--end-of-options", "HEAD", "--")
	if err != nil {
		return nil, err
	}
	counts := make([]int, weeks)
	for _, field := range strings.Fields(out) {
		seconds, err := strconv.ParseInt(field, 10, 64)
		if err != nil {
			return nil, err
		}
		if ago := int(max(now.Sub(time.Unix(seconds, 0)), 0) / week); ago < weeks {
			counts[weeks-1-ago]++
		}
	}
	return counts, nil
}

// treeArgs compare a commit with its parent, or all of it where it has none.
func treeArgs(id, parent string, options ...string) []string {
	args := append([]string{"diff-tree", "-r", "--root", "--no-commit-id", "--find-renames"}, options...)
	args = append(args, "--end-of-options")
	if parent != "" {
		args = append(args, parent)
	}
	return append(args, id, "--")
}

// Touched are the files a commit changes against parent. Each change is in Index.
func Touched(ctx context.Context, root, id, parent string) ([]Change, error) {
	out, err := run(ctx, root, nil, treeArgs(id, parent, "-z", "--raw")...)
	if err != nil {
		return nil, err
	}
	var all []Change
	records := strings.Split(out, "\x00")
	for i := 0; i+1 < len(records); i += 2 {
		// Two modes and two hashes stand before the kind, and behind that how alike the two files are.
		f := strings.Fields(strings.TrimPrefix(records[i], ":"))
		if len(f) != 5 {
			break
		}
		const submodule = "160000"
		c := Change{Path: records[i+1], Index: Kind(f[4][0]), Submodule: f[0] == submodule || f[1] == submodule}
		if (c.Index == Renamed || c.Index == Copied) && i+2 < len(records) {
			c.From, c.Path = c.Path, records[i+2]
			i++
		}
		all = append(all, c)
	}
	return all, nil
}

// CompareCommit returns what a commit changes in the file of c, one of Touched.
func CompareCommit(ctx context.Context, root, id, parent string, c Change) (Diff, error) {
	args := append(treeArgs(id, parent, append([]string{"--patch"}, compareOptions...)...), c.Path)
	if c.From != "" {
		args = append(args, c.From)
	}
	return compare(ctx, root, nil, args, false)
}
