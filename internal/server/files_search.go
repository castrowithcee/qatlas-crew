package server

import (
	"context"
	"path/filepath"

	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
)

func (c *client) filesFind(p api.FilesSearch) (any, error) { return c.fileSearch(p, false) }

func (c *client) filesGrep(p api.FilesSearch) (any, error) { return c.fileSearch(p, true) }

// maxSearchName is the longest name of a search, in bytes.
const maxSearchName = 64

// fileSearch ends the search of the same name before it. It is called by the goroutine that reads requests, so searches
// are ended in the order they were asked for.
func (c *client) fileSearch(p api.FilesSearch, content bool) (any, error) {
	if p.Query == "" {
		// Nothing to search for: this only ends the search before.
		c.files.searches.end(p.Search)
		return api.FileMatches{Matches: []api.FileMatch{}}, nil
	}
	if len(p.Query) > maxPattern || len(p.Search) > maxSearchName {
		return nil, invalid("the query or the name of the search is too long")
	}
	ctx, cancel := context.WithCancel(context.Background())
	ended := c.files.searches.begin(p.Search, cancel)
	later, err := c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		defer ended()
		tree, root, err := c.openFiles(p.FilesAt)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tree.Close() }()
		q := files.Query{Dir: p.Path, Text: p.Query, Content: content}
		if _, err := files.Check(p.Path); err == nil && !p.Ignored {
			q.Skip = ignoredBelow(ctx, root, p.Path)
		}
		found, err := tree.Search(ctx, q)
		if err != nil {
			return nil, fileError(err)
		}
		out := api.FileMatches{Root: root, Matches: []api.FileMatch{}, End: string(found.End), Limit: found.Limit}
		for _, m := range found.Matches {
			out.Matches = append(out.Matches, api.FileMatch{
				Path: m.Path, Kind: string(m.Kind), Hidden: m.Hidden, Line: m.Line, Text: m.Text,
			})
		}
		if !content {
			markMatches(ctx, root, out.Matches)
		}
		return out, nil
	})
	if err != nil {
		ended()
	}
	return later, err
}

// ignoredBelow tells a search what git ignores, in the repository it starts in and in those it comes across. A
// repository git cannot tell about is searched as a whole.
func ignoredBelow(ctx context.Context, root, start string) func(string, bool) bool {
	ignored := map[string]bool{}
	load := func(repo string) {
		ctx, cancel := context.WithTimeout(ctx, gitTimeout)
		defer cancel()
		paths, err := git.Ignored(ctx, githost.Local, githost.Path(repo))
		if err != nil {
			return
		}
		for _, p := range paths {
			ignored[filepath.Join(repo, filepath.FromSlash(p))] = true
		}
	}
	if repo := repoRoot(filepath.Join(root, filepath.FromSlash(start))); repo != "" {
		load(repo)
	}
	return func(rel string, dir bool) bool {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if ignored[path] {
			return true
		}
		if dir && githost.IsRoot(path) {
			load(path)
		}
		return false
	}
}
