package server

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	// defaultCommits and maxCommits bound a page of the history.
	defaultCommits = 100
	maxCommits     = 500
	// maxGitLine and maxGitBody bound the texts of a commit.
	maxGitLine = 1 << 10
	maxGitBody = 16 << 10
	// maxDiffLine bounds a line of a diff. Even escaped six times over as JSON it fits into a frame.
	maxDiffLine = 256 << 10
)

// commitID is a commit by its hash, which cannot pass for an option or a range.
var commitID = regexp.MustCompile(`^[0-9a-fA-F]{4,64}$`)

func wireCommit(e git.LogEntry) api.GitCommit {
	return api.GitCommit{
		ID: e.ID, Parent: e.Parent, Merge: e.Merge, Author: clip(e.Author, maxGitLine), When: millis(e.When),
		Refs: clip(e.Refs, maxGitLine), Remotes: clipNames(e.Remotes, maxGitLine), Subject: clip(e.Subject, maxGitLine), Body: clip(e.Body, maxGitBody),
	}
}

// clipNames returns the names from the first on that have at most n bytes together.
func clipNames(names []string, n int) []string {
	for i, name := range names {
		if n -= len(name); n < 0 {
			return names[:i]
		}
	}
	return names
}

func (c *client) gitLog(p api.GitLogRead) (any, error) {
	if strings.HasPrefix(p.From, "-") || strings.ContainsRune(p.From+p.Path, 0) || p.Skip < 0 {
		return nil, invalid("the start of the history is not valid")
	}
	n := p.Limit
	if n <= 0 {
		n = defaultCommits
	}
	n = min(n, maxCommits)
	return c.repoLater(p.GitAt, func(ctx context.Context, root string) (any, error) {
		// One more tells whether another page follows.
		log, err := git.Log(ctx, githost.Local, githost.Path(root), p.From, p.Path, p.Skip, n+1)
		if err != nil {
			return nil, err
		}
		all := make([]api.GitCommit, len(log))
		for i, e := range log {
			all[i] = wireCommit(e)
		}
		out := api.GitHistory{Commits: fitting(all[:min(n, len(all))])}
		if len(out.Commits) < len(all) {
			out.Next = p.Skip + len(out.Commits)
		}
		return out, nil
	})
}

// commitAt reads the commit id and the files it changes.
func commitAt(ctx context.Context, root, id string) (git.LogEntry, []git.Change, error) {
	if !commitID.MatchString(id) {
		return git.LogEntry{}, nil, invalid("the commit is not a hash")
	}
	log, err := git.Log(ctx, githost.Local, githost.Path(root), id, "", 0, 1)
	if err != nil {
		return git.LogEntry{}, nil, err
	}
	if len(log) == 0 {
		return git.LogEntry{}, nil, fmt.Errorf("%w: no such commit", state.ErrNotFound)
	}
	files, err := git.Touched(ctx, githost.Local, githost.Path(root), log[0].ID, log[0].Parent)
	return log[0], files, err
}

func (c *client) gitCommit(p api.GitCommitRead) (any, error) {
	return c.repoLater(p.GitAt, func(ctx context.Context, root string) (any, error) {
		commit, files, err := commitAt(ctx, root, p.Commit)
		if err != nil {
			return nil, err
		}
		out := api.GitCommitFiles{Commit: wireCommit(commit), Files: fitting(wireChanges(files)), Total: len(files)}
		out.Truncated = len(out.Files) < out.Total
		return out, nil
	})
}

func (c *client) gitCommitDiff(p api.GitCommitDiffRead) (any, error) {
	return c.repoLater(p.GitAt, func(ctx context.Context, root string) (any, error) {
		commit, files, err := commitAt(ctx, root, p.Commit)
		if err != nil {
			return nil, err
		}
		change, err := findChange(files, p.Path)
		if err != nil {
			return nil, err
		}
		d, err := git.CompareCommit(ctx, githost.Local, githost.Path(root), commit.ID, commit.Parent, change)
		if err != nil {
			return nil, err
		}
		return diffPart(d, p.Offset), nil
	})
}

// diffPart puts as many lines from offset on into the answer as fit, at least one.
func diffPart(d git.Diff, offset int) api.GitDiff {
	out := api.GitDiff{Revision: revision(d), Binary: d.Binary, Cut: d.Cut, OldMode: d.OldMode, NewMode: d.NewMode}
	offset = max(0, offset)
	size, sent := 0, 0
	for _, h := range d.Hunks {
		from := max(0, offset-out.Total)
		start := out.Total
		out.Total += len(h.Lines)
		if from >= len(h.Lines) || out.Next > 0 {
			continue
		}
		part := api.GitHunk{
			OldStart: h.OldStart, OldLines: h.OldLines, NewStart: h.NewStart, NewLines: h.NewLines,
			Section: clip(h.Section, maxGitLine), Resumed: from > 0, Lines: []string{},
		}
		for i := from; i < len(h.Lines); i++ {
			l := h.Lines[i]
			text := string(l.Sign) + clip(l.Text, maxDiffLine)
			b, _ := json.Marshal(text)
			if size += len(b) + 1; size > maxFilePart && sent > 0 {
				out.Next = start + i
				break
			}
			if l.NoBreak {
				part.NoBreak = append(part.NoBreak, len(part.Lines))
			}
			if len(l.Text) > maxDiffLine {
				part.Shortened = append(part.Shortened, len(part.Lines))
			}
			part.Lines = append(part.Lines, text)
			sent++
		}
		if len(part.Lines) > 0 {
			out.Hunks = append(out.Hunks, part)
		}
	}
	return out
}

// clip shortens s to at most n bytes without splitting a character. Unlike truncate it keeps bytes that are not
// UTF-8, which then show as replacement characters.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
