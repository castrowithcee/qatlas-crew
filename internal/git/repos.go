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

// Repo returns the root of the working tree at rel below root, "/" between the names and empty for root itself. It
// takes only what Repos would find, so rel leads neither out of root nor through a link, and no .git that is a link.
func Repo(root, rel string) (string, bool) {
	dir := filepath.Clean(root)
	if rel != "" {
		names := strings.Split(rel, "/")
		if len(names) > repoDepth || !filepath.IsLocal(filepath.FromSlash(rel)) {
			return "", false
		}
		for _, name := range names {
			if name == "" || strings.HasPrefix(name, ".") || name == "node_modules" || strings.ContainsRune(name, filepath.Separator) {
				return "", false
			}
			dir = filepath.Join(dir, name)
			if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
				return "", false
			}
		}
	}
	if info, err := os.Lstat(filepath.Join(dir, ".git")); err != nil || info.Mode()&os.ModeSymlink != 0 || !IsRoot(dir) {
		return "", false
	}
	return dir, true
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
