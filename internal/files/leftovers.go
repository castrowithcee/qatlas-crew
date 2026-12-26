package files

import (
	"cmp"
	"errors"
	"io/fs"
	"path"
	"strings"
	"time"
)

// ErrStalled says that no part of a file has arrived for so long that it was given up.
var ErrStalled = errors.New("the transfer stalled for too long and the file was given up")

// leftoverAge is how long a temporary file has to be untouched before it counts as left behind. Whoever writes one
// touches it far more often. On a shared drive that may be another machine, whose clock may be hours off.
const leftoverAge = 24 * time.Hour

// Abandon is Discard for a reason, which later calls return.
func (in *Incoming) Abandon(why error) {
	in.mu.Lock()
	in.wrong = cmp.Or(in.wrong, why)
	in.mu.Unlock()
	in.Discard()
}

// Touch marks the file as still in use, also while nothing is written to it. It does not wait.
func (in *Incoming) Touch(now time.Time) {
	if !in.use.TryRLock() {
		return
	}
	defer in.use.RUnlock()
	if in.f != nil {
		_ = in.t.root.Chtimes(in.tmp, time.Time{}, now)
	}
}

// Sweep removes temporary files that a crashed transfer has left in the folder rel. It is a courtesy: what it
// cannot do stays.
func (t *Tree) Sweep(rel string, now time.Time) {
	if rel == "." {
		rel = ""
	}
	dir, err := Check(rel)
	if err != nil {
		return
	}
	if dir != "." {
		if info, err := t.there(dir); err != nil || info == nil || !info.IsDir() {
			return
		}
	}
	f, err := t.root.Open(dir)
	if err != nil {
		return
	}
	entries, _ := f.ReadDir(-1)
	_ = f.Close()
	for _, e := range entries {
		if !isPartName(e.Name()) || e.Type() != 0 {
			continue
		}
		name := path.Join(dir, e.Name())
		info, err := t.root.Lstat(name)
		if err == nil && info.Mode().Type() == fs.FileMode(0) && now.Sub(info.ModTime()) >= leftoverAge {
			_ = t.root.Remove(name)
		}
	}
}

// isPartName reports whether name is one that partName makes.
func isPartName(name string) bool {
	middle, ok := strings.CutPrefix(name, partPrefix)
	if ok {
		middle, ok = strings.CutSuffix(middle, partSuffix)
	}
	return ok && len(middle) == 26 && strings.Trim(middle, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") == ""
}
