package server

import (
	"context"
	"encoding/json"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
)

// maxMarkedRepos bounds the repositories that are asked for a folder outside of every repository.
const maxMarkedRepos = 32

var markRank = map[string]int{
	api.MarkIgnored: 1, api.MarkStaged: 2, api.MarkNew: 3, api.MarkModified: 4, api.MarkConflict: 5,
}

// marks collects the strongest mark of each name.
type marks map[string]string

func (m marks) add(name, mark string) {
	if markRank[mark] > markRank[m[name]] {
		m[name] = mark
	}
}

func changeMark(c git.Change) string {
	switch {
	case c.Unmerged:
		return api.MarkConflict
	case c.Untracked:
		return api.MarkNew
	case c.Tree != git.Same:
		return api.MarkModified
	}
	return api.MarkStaged
}

// filesMarks never fails because of git: what git does not tell has no mark.
func (c *client) filesMarks(p api.FilesMarks) (any, error) {
	ctx, cancel := context.WithCancel(context.Background())
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		tree, root, err := c.openFiles(p.FilesAt)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tree.Close() }()
		// Listing checks that the path is a folder below the root.
		entries, _, err := tree.List(p.Path)
		if err != nil {
			return nil, fileError(err)
		}
		ctx, cancel := context.WithTimeout(ctx, gitTimeout)
		defer cancel()
		dir := filepath.Join(root, filepath.FromSlash(p.Path))
		found, ignored := marks{}, false
		if repo := repoRoot(dir); repo != "" {
			ignored = repoMarks(ctx, repo, dir, found)
		} else {
			childMarks(ctx, dir, entries, found)
		}
		return markPart(root, found, ignored, p.Revision), nil
	})
}

// repoMarks adds the marks of the entries of dir, which lies in repo, and reports whether dir itself is ignored.
func repoMarks(ctx context.Context, repo, dir string, out marks) (ignored bool) {
	rel, err := filepath.Rel(repo, dir)
	if err != nil {
		return false
	}
	prefix := ""
	if rel != "." {
		prefix = filepath.ToSlash(rel) + "/"
	}
	if work, err := git.Status(ctx, githost.Local, githost.Path(repo)); err == nil {
		for _, change := range work.Changes {
			if rest, ok := strings.CutPrefix(change.Path, prefix); ok {
				name, _, _ := strings.Cut(rest, "/")
				out.add(name, changeMark(change))
			}
		}
	}
	paths, err := git.Ignored(ctx, githost.Local, githost.Path(repo))
	if err != nil {
		return false
	}
	for _, path := range paths {
		if strings.HasSuffix(path, "/") && strings.HasPrefix(prefix, path) {
			return true
		}
		if rest, ok := strings.CutPrefix(path, prefix); ok {
			if name := strings.TrimSuffix(rest, "/"); !strings.Contains(name, "/") {
				out.add(name, api.MarkIgnored)
			}
		}
	}
	return false
}

// markMatches gives found names the marks git has for them, a folder the strongest of what is in it.
func markMatches(ctx context.Context, root string, matches []api.FileMatch) {
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	repos, known := map[string]string{}, map[string]marks{}
	for i, m := range matches {
		full := filepath.Join(root, filepath.FromSlash(m.Path))
		dir := full
		if m.Kind != api.FileKindDir {
			dir = filepath.Dir(full)
		}
		repo, asked := repos[dir]
		if !asked {
			repo = repoRoot(dir)
			repos[dir] = repo
		}
		if repo == "" {
			continue
		}
		if _, ok := known[repo]; !ok {
			if len(known) == maxMarkedRepos {
				continue
			}
			known[repo] = changesBelow(ctx, repo)
		}
		rel, err := filepath.Rel(repo, full)
		if err != nil {
			continue
		}
		matches[i].Mark = known[repo].of(filepath.ToSlash(rel))
	}
}

// changesBelow are the marks of all changed paths of repo and of the folders above them, "." for repo itself. Git names
// a repository below that it does not track with a slash at the end, and nothing in it.
func changesBelow(ctx context.Context, repo string) marks {
	out := marks{}
	work, err := git.Status(ctx, githost.Local, githost.Path(repo))
	if err != nil {
		return out
	}
	for _, change := range work.Changes {
		mark := changeMark(change)
		out.add(change.Path, mark)
		for dir := path.Dir(change.Path); ; dir = path.Dir(dir) {
			out.add(dir, mark)
			if dir == "." {
				break
			}
		}
	}
	return out
}

// of is the mark of name among those of changesBelow.
func (m marks) of(name string) string {
	if mark := m[name]; mark != "" {
		return mark
	}
	for dir := name; dir != "."; dir = path.Dir(dir) {
		if mark := m[dir+"/"]; mark != "" {
			return mark
		}
	}
	return ""
}

// childMarks marks the folders that are repositories with the strongest mark of their changes.
func childMarks(ctx context.Context, dir string, entries []files.Entry, out marks) {
	asked := 0
	for _, e := range entries {
		path := filepath.Join(dir, e.Name)
		if e.Kind != files.KindDir || e.Broken || !githost.IsRoot(path) {
			continue
		}
		if asked++; asked > maxMarkedRepos {
			return
		}
		if work, err := git.Status(ctx, githost.Local, githost.Path(path)); err == nil {
			for _, change := range work.Changes {
				out.add(e.Name, changeMark(change))
			}
		}
	}
}

func markPart(root string, found marks, ignored bool, known string) api.FileMarks {
	out := api.FileMarks{Root: root, Ignored: ignored, Revision: revision([]any{found, ignored})}
	if out.Revision == known {
		out.Unchanged, out.Ignored = true, false
		return out
	}
	size := 0
	for _, name := range slices.Sorted(maps.Keys(found)) {
		b, _ := json.Marshal(name)
		if size += len(b) + 12; size > maxFilePart {
			out.Truncated = true
			break
		}
		if out.Marks == nil {
			out.Marks = map[string]string{}
		}
		out.Marks[name] = found[name]
	}
	return out
}
