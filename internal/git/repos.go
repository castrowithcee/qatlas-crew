package git

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The bounds of the search for repositories.
const (
	repoDepth   = 3
	repoFolders = 5000
)

// IsRoot reports whether dir is the root of a working tree. As for git itself, a folder .git counts only with a HEAD,
// and a file .git, as in a linked worktree or a submodule, counts as it is.
func IsRoot(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, ".git"))
	if err != nil {
		return false
	}
	if !info.IsDir() {
		return info.Mode().IsRegular()
	}
	// A folder the user may not read counts too: git then says why.
	_, err = os.Lstat(filepath.Join(dir, ".git", "HEAD"))
	return err == nil || os.IsPermission(err)
}

// Repos returns the roots of all working trees in root, itself first, then by path. It looks repoDepth folders deep,
// also into folders git ignores, but not into hidden ones, node_modules or links. A folder it cannot read is left out.
func Repos(ctx context.Context, root string) ([]string, error) {
	var repos []string
	level, seen := []string{filepath.Clean(root)}, 0
	for depth := 0; depth <= repoDepth && len(level) > 0; depth++ {
		level = level[:min(len(level), repoFolders-seen)]
		seen += len(level)
		var next []string
		for _, dir := range level {
			if err := context.Cause(ctx); err != nil {
				return nil, err
			}
			if IsRoot(dir) {
				repos = append(repos, dir)
			}
			next = append(next, folders(dir)...)
		}
		level = next
	}
	slices.Sort(repos)
	return repos, nil
}

// folders returns the folders in dir worth a look.
func folders(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var all []string
	for _, e := range entries {
		// Type is that of the entry itself, so a link to a folder is no folder here.
		if e.Type().IsDir() && !strings.HasPrefix(e.Name(), ".") && e.Name() != "node_modules" {
			all = append(all, filepath.Join(dir, e.Name()))
		}
	}
	return all
}
