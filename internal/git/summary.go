package git

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Summary is how a working tree stands, in numbers.
type Summary struct {
	// Branch is the branch, or the short commit where none is checked out.
	Branch   string
	Detached bool
	// Upstream says that the branch has one that Ahead and Behind were counted against. Without it nothing says that
	// the commits are anywhere else.
	Upstream      bool
	Ahead, Behind int
	// Files counts the paths that are not as in the last commit.
	Files int
	// Added and Removed count lines, those of untracked files as added.
	Added, Removed int
}

// Brief returns the Summary of the working tree root without the lines, which take another run of git.
func Brief(ctx context.Context, root string) (Summary, error) {
	settings, err := noFilters(ctx, root)
	if err != nil {
		return Summary{}, err
	}
	w, err := status(ctx, root, settings)
	if err != nil {
		return Summary{}, err
	}
	return summary(w), nil
}

func summary(w Work) Summary {
	return Summary{
		Branch: w.Branch, Detached: w.Detached, Upstream: w.compared, Ahead: w.Ahead, Behind: w.Behind,
		Files: len(w.Changes),
	}
}

// Counter reads the Summary of one working tree again and again. It asks for the configuration and counts the lines
// only after something has changed, because starting programs is what costs. It is not for use by several goroutines.
type Counter struct {
	root           string
	config         configCache
	seen           string // what the lines were counted from
	added, removed int

	watch *changeWatch // nil without one
	last  Summary
	at    time.Time // when last was read, zero to read again
}

// NewCounter returns a Counter of the working tree root, to be closed.
func NewCounter(root string) *Counter { return &Counter{root: root} }

// Close ends the watch for changes.
func (c *Counter) Close() {
	if c.watch != nil {
		c.watch.close()
	}
	c.watch, c.at = nil, time.Time{}
}

// Read returns how the working tree stands now.
func (c *Counter) Read(ctx context.Context) (Summary, error) {
	if c.watch == nil {
		dirs := []string{c.root}
		if own, common := gitDirs(c.root); own != "" && own != filepath.Join(c.root, ".git") {
			dirs = append(dirs, common) // holds the folder of the linked working tree too
		}
		c.watch = watchChanges(dirs...)
	} else if quiet := c.watch.quiet(); quiet && !c.at.IsZero() && time.Since(c.at) < keepSettings {
		return c.last, nil
	}
	c.at = time.Time{}
	now := time.Now()
	s, err := c.read(ctx)
	if err == nil {
		c.last, c.at = s, now
	}
	return s, err
}

func (c *Counter) read(ctx context.Context) (Summary, error) {
	settings, err := c.config.noFilters(ctx, c.root)
	if err != nil {
		return Summary{}, err
	}
	w, err := status(ctx, c.root, settings)
	if err != nil {
		return Summary{}, err
	}
	s := summary(w)
	if s.Files == 0 {
		c.seen, c.added, c.removed = "", 0, 0
		return s, nil
	}
	if seen := fmt.Sprint(w.Commit, w.Changes, Stamp(c.root, w.Changes)); seen != c.seen {
		added, removed, err := countLines(ctx, c.root, settings, w)
		if err != nil {
			return Summary{}, err
		}
		c.seen, c.added, c.removed = seen, added, removed
	}
	s.Added, s.Removed = c.added, c.removed
	return s, nil
}

func countLines(ctx context.Context, root string, settings []string, w Work) (added, removed int, err error) {
	// Without a commit there is nothing to compare with in one go: what is staged, then what was changed since.
	sides := [][]string{{"HEAD"}}
	if w.Commit == "" {
		sides = [][]string{{"--cached"}, nil}
	}
	for _, side := range sides {
		args := []string{"diff", "--numstat", "-z", "--no-ext-diff", "--no-textconv", "--no-color",
			"--ignore-submodules=dirty", "--find-renames"}
		out, err := run(ctx, root, settings, append(append(args, side...), "--")...)
		if err != nil {
			return 0, 0, err
		}
		a, r := numstat(out)
		added, removed = added+a, removed+r
	}
	return added + untrackedLines(root, w.Changes), removed, nil
}

// numstat sums the records of "diff --numstat -z". A binary file has "-" for both numbers.
func numstat(out string) (added, removed int) {
	records := strings.Split(out, "\x00")
	for i := 0; i < len(records); i++ {
		f := strings.SplitN(records[i], "\t", 3)
		if len(f) != 3 {
			continue
		}
		a, _ := strconv.Atoi(f[0])
		r, _ := strconv.Atoi(f[1])
		added, removed = added+a, removed+r
		if f[2] == "" {
			i += 2 // the two paths of a rename follow, which may look like anything
		}
	}
	return added, removed
}

// The bounds of counting untracked files, which git does not do.
// shortcut: what lies beyond them counts no lines, raise them if real work does not fit.
const (
	maxUntrackedFile  = 1 << 20
	maxUntrackedTotal = 8 << 20
	maxUntrackedFiles = 1000
)

func untrackedLines(root string, changes []Change) (lines int) {
	files, total := 0, int64(0)
	for _, c := range changes {
		if !c.Untracked {
			continue
		}
		path := filepath.Join(root, filepath.FromSlash(c.Path))
		// Only a regular file is opened: a link leads elsewhere, and a pipe would block.
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > maxUntrackedFile {
			continue
		}
		if files, total = files+1, total+info.Size(); files > maxUntrackedFiles || total > maxUntrackedTotal {
			break
		}
		lines += fileLines(path)
	}
	return lines
}

// fileLines counts the lines of a text file, 0 for a binary one.
func fileLines(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxUntrackedFile))
	if err != nil || len(data) == 0 || bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0 {
		return 0
	}
	n := bytes.Count(data, []byte{'\n'})
	if data[len(data)-1] != '\n' {
		n++
	}
	return n
}

// gitDirs returns the git folder of a working tree and the one it shares with
// the others of its repository, both empty if there is none.
func gitDirs(root string) (own, common string) {
	own = filepath.Join(root, ".git")
	if info, err := os.Stat(own); err != nil {
		return "", ""
	} else if !info.IsDir() {
		link, err := os.ReadFile(own)
		path, ok := strings.CutPrefix(strings.TrimSpace(string(link)), "gitdir: ")
		if err != nil || !ok {
			return "", ""
		}
		own = from(root, path)
	}
	if path, err := os.ReadFile(filepath.Join(own, "commondir")); err == nil {
		return own, from(own, strings.TrimSpace(string(path)))
	}
	return own, own
}

func from(dir, path string) string {
	path = filepath.FromSlash(path)
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(dir, path)
}
