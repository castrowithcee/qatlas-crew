package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/githost"
)

const (
	// blameDeadline is long, because the blame of a long history takes long. The client can stop it.
	blameDeadline = 2 * time.Minute
	// maxBlameText bounds the text of a version, so that it fits into a frame even escaped.
	maxBlameText = 256 << 10
	// maxBlameName bounds the names and subjects of the commits.
	maxBlameName = 200
	// binaryProbe is how much of a file is searched for a NUL byte.
	binaryProbe = 8000
)

func init() {
	methods[api.MethodGitBlame] = handle((*client).gitBlame)
	methods[api.MethodGitBlameText] = handle((*client).gitBlameText)
}

// blameAt is a file in its repository.
type blameAt struct {
	// root is the repository, repo its name for the folder of the request, name the file in it.
	root, repo, name string
	// path is the file in the working tree.
	path string
}

// locateBlame finds the repository of the file of p. A version at a commit is named within that repository only.
func (c *client) locateBlame(p api.GitBlameRead) (blameAt, error) {
	dir, err := c.fileRoot(p.FilesAt)
	if err != nil {
		return blameAt{}, err
	}
	if _, err := files.Check(p.Path); err != nil || p.Path == "" {
		return blameAt{}, invalid("the path of a file below the folder is needed")
	}
	path := filepath.Join(dir, filepath.FromSlash(p.Path))
	root := repoRoot(filepath.Dir(path))
	if root == "" {
		return blameAt{}, invalid("not in a git repository")
	}
	repo, err := filepath.Rel(dir, root)
	if err != nil {
		return blameAt{}, fileError(err)
	}
	if repo = filepath.ToSlash(repo); repo == "." {
		repo = ""
	}
	at := blameAt{root: root, repo: repo, path: path}
	if p.Commit != "" {
		if !commitID.MatchString(p.Commit) {
			return blameAt{}, invalid("the commit is not a hash")
		}
		if !filepath.IsLocal(filepath.FromSlash(p.Name)) || strings.ContainsRune(p.Name, 0) {
			return blameAt{}, invalid("the name of the file in the repository is not valid")
		}
		at.name = p.Name
		return at, nil
	}
	name, err := filepath.Rel(root, path)
	if err != nil {
		return blameAt{}, fileError(err)
	}
	at.name = filepath.ToSlash(name)
	return at, nil
}

// head returns the first bytes of the version of the file, and whether there are more.
func (at blameAt) head(ctx context.Context, commit string, limit int) ([]byte, bool, error) {
	if commit != "" {
		return git.Content(ctx, githost.Local, githost.Path(at.root), commit, at.name, limit)
	}
	info, err := os.Lstat(at.path)
	switch {
	case err != nil:
		return nil, false, fileError(err)
	case !info.Mode().IsRegular():
		return nil, false, invalid("not a regular file")
	}
	f, err := os.Open(at.path)
	if err != nil {
		return nil, false, fileError(err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)))
	if err != nil {
		return nil, false, fileError(err)
	}
	return data, info.Size() > int64(len(data)), nil
}

// blameLater runs fn for the file of p, until a request with Stop for the same ends it.
func (c *client) blameLater(p api.GitBlameRead, fn func(ctx context.Context, at blameAt) (any, error)) (any, error) {
	stopping := p.Stop
	p.Stop = false
	id, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	key := string(id)
	c.files.mu.Lock()
	defer c.files.mu.Unlock()
	if stop := c.files.blames[key]; stop != nil {
		(*stop)()
		delete(c.files.blames, key)
	}
	if stopping {
		return api.GitBlame{}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), blameDeadline)
	if c.files.blames == nil {
		c.files.blames = map[string]*context.CancelFunc{}
	}
	c.files.blames[key] = &cancel
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		defer func() {
			c.files.mu.Lock()
			defer c.files.mu.Unlock()
			if c.files.blames[key] == &cancel {
				delete(c.files.blames, key)
			}
		}()
		at, err := c.locateBlame(p)
		if err != nil {
			return nil, err
		}
		out, err := fn(ctx, at)
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
			return nil, invalid("stopped")
		case err != nil:
			return nil, gitError(err)
		}
		return out, nil
	})
}

func (c *client) gitBlameText(p api.GitBlameRead) (any, error) {
	if p.Commit == "" {
		return nil, invalid("a commit is needed")
	}
	return c.blameLater(p, func(ctx context.Context, at blameAt) (any, error) {
		data, cut, err := at.head(ctx, p.Commit, maxBlameText)
		if err != nil {
			return nil, err
		}
		if binaryData(data) {
			return api.GitBlameText{Binary: true}, nil
		}
		return api.GitBlameText{Text: string(data), Cut: cut}, nil
	})
}

func binaryData(data []byte) bool { return bytes.IndexByte(data[:min(len(data), binaryProbe)], 0) >= 0 }

func (c *client) gitBlame(p api.GitBlameRead) (any, error) {
	return c.blameLater(p, func(ctx context.Context, at blameAt) (any, error) {
		out := api.GitBlame{Repo: at.repo, Name: at.name}
		data, _, err := at.head(ctx, p.Commit, binaryProbe)
		switch {
		case errors.Is(err, git.ErrNotTracked) || errors.Is(err, git.ErrNoCommit):
			out.NotTracked = true
			return out, nil
		case err != nil:
			return nil, err
		case len(data) == 0 || binaryData(data): // git refuses to blame an empty file
			return out, nil
		}
		// One more tells whether further lines follow.
		b, err := git.Blame(ctx, githost.Local, githost.Path(at.root), p.Commit, at.name, api.MaxBlameLines+1)
		switch {
		case errors.Is(err, git.ErrNotTracked) || errors.Is(err, git.ErrNoCommit):
			out.NotTracked = true
			return out, nil
		case err != nil:
			return nil, err
		}
		wireBlame(&out, b)
		return out, nil
	})
}

// wireBlame puts as many lines into out as fit into an answer.
func wireBlame(out *api.GitBlame, b git.Blamed) {
	out.Shallow = b.Shallow
	known := map[*git.BlameCommit]int{}
	size := 0
	for i, l := range b.Lines {
		n, ok := known[l.Commit]
		if !ok {
			n = len(out.Commits)
			known[l.Commit] = n
			w := api.GitBlameCommit{ID: l.Commit.ID, Boundary: l.Commit.Boundary, Previous: l.Commit.Previous,
				PreviousName: l.Commit.PreviousFile}
			if !l.Commit.Uncommitted() {
				w.Author, w.Subject, w.When = clip(l.Commit.Author, maxBlameName), clip(l.Commit.Summary, maxBlameName), millis(l.Commit.When)
			}
			data, _ := json.Marshal(w)
			size += len(data)
			out.Commits = append(out.Commits, w)
		}
		if size += 8; i == api.MaxBlameLines || size > maxFilePart {
			out.Cut = true
			return
		}
		out.Lines = append(out.Lines, n)
	}
}
