package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Tracking is where the head of a working tree is.
type Tracking struct {
	// Branch is the branch, or the short commit where none is checked out.
	Branch   string
	Detached bool
	// Ahead and Behind count the commits only the branch or only its upstream has.
	Ahead, Behind int
}

// Tracker tells again and again where the head of a working tree is, without
// looking at its files. It runs git only after something has changed, because
// starting programs is what costs. It is not for use by several goroutines.
type Tracker struct {
	root     string
	last     Tracking
	upstream string // full name of the ref, empty for none
	stamp    string // of the files last was read from, empty if they may be newer
}

// NewTracker returns a Tracker of the working tree root.
func NewTracker(root string) *Tracker { return &Tracker{root: root} }

// Root returns the working tree.
func (t *Tracker) Root() string { return t.root }

// Read returns where the head is now.
func (t *Tracker) Read(ctx context.Context) (Tracking, error) {
	stamp := t.files()
	if stamp != "" && stamp == t.stamp {
		return t.last, nil
	}
	t.stamp = ""
	last, upstream, err := readTracking(ctx, t.root)
	if err != nil {
		return Tracking{}, err
	}
	if upstream == t.upstream { // else the stamp lacks the new one
		t.stamp = stamp
	}
	t.last, t.upstream = last, upstream
	return last, nil
}

func readTracking(ctx context.Context, root string) (t Tracking, upstream string, err error) {
	out, err := run(ctx, root, nil, "symbolic-ref", "--quiet", "HEAD")
	var refused *Error
	if errors.As(err, &refused) && refused.code == 1 {
		out, err = run(ctx, root, nil, "rev-parse", "--short=8", "HEAD")
		return Tracking{Branch: strings.TrimSpace(out), Detached: true}, "", err
	}
	if err != nil {
		return Tracking{}, "", err
	}
	ref := strings.TrimSpace(out)
	out, err = run(ctx, root, nil, "for-each-ref", "--format=%(upstream) %(upstream:track,nobracket)", ref)
	if err != nil {
		return Tracking{}, "", err
	}
	upstream, counts, _ := strings.Cut(strings.TrimSpace(out), " ")
	t.Branch = strings.TrimPrefix(ref, heads)
	t.Ahead, t.Behind, _ = track(counts)
	return t, upstream, nil
}

// files describes the files that say where the head, its branch and the
// upstream are. It is empty if they cannot be found.
func (t *Tracker) files() string {
	own, common := gitDirs(t.root)
	head, err := os.ReadFile(filepath.Join(own, "HEAD"))
	if own == "" || err != nil {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n%q\n", own, head)
	paths := []string{
		filepath.Join(own, "config.worktree"), filepath.Join(common, "config"), filepath.Join(common, "packed-refs"),
		// Where refs are kept in the reftable format, that of a linked working tree apart.
		filepath.Join(own, "reftable", "tables.list"), filepath.Join(common, "reftable", "tables.list"),
	}
	ref, _ := strings.CutPrefix(strings.TrimSpace(string(head)), "ref: ")
	for _, name := range []string{ref, t.upstream} {
		if strings.HasPrefix(name, "refs/") {
			paths = append(paths, filepath.Join(common, filepath.FromSlash(name)))
		}
	}
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil {
			fmt.Fprintf(&b, "%d %d", info.Size(), info.ModTime().UnixNano())
		}
		b.WriteByte('\n')
	}
	return b.String()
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
