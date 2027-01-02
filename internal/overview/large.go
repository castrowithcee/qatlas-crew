package overview

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/castrowithcee/qatlas-kit/codemetrics"
	"github.com/castrowithcee/qatlas-kit/git"

	"github.com/castrowithcee/qatlas-crew/internal/githost"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

const (
	largeFormat = 1
	// changedDays is the span in which the commits that change a file are counted.
	changedDays = 30
)

// Large measures the files of repositories. It keeps the last measurement of each in one file in Dir, nothing where Dir
// is empty, so that only changed files are read again.
type Large struct {
	Dir  string
	Host git.Host
}

type largeKept struct {
	Stamp  string             `json:"stamp"`
	Result codemetrics.Result `json:"result"`
}

// Stamp changes whenever the measurement of root may change, and reads no file. It is empty where git cannot tell, and
// root then has to be measured to know.
func (l Large) Stamp(ctx context.Context, root string, skip []string) (string, error) {
	if !githost.IsRoot(root) {
		return "", nil
	}
	work, err := git.Status(ctx, githost.Background, githost.Path(root))
	if err != nil {
		return "", err
	}
	h := sha256.New()
	// The day lets the commits of the last days move on.
	fmt.Fprintf(h, "%d %s %s %q\n", codemetrics.RulesVersion, time.Now().Format(time.DateOnly), work.Commit, skip)
	for _, c := range work.Changes {
		fmt.Fprintf(h, "%q %v %v %v", c.Path, c.Index, c.Tree, c.Untracked)
		if info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(c.Path))); err == nil {
			fmt.Fprintf(h, " %d %d", info.Size(), info.ModTime().UnixNano())
		}
		fmt.Fprintln(h)
	}
	return hex.EncodeToString(h.Sum(nil)[:16]), nil
}

// Known returns the measurement of root that was made at stamp.
func (l Large) Known(root, stamp string) (codemetrics.Result, bool) {
	if stamp == "" {
		return codemetrics.Result{}, false
	}
	kept := l.load(root)
	return kept.Result, kept.Stamp == stamp
}

// Measure measures root with low priority, reading only the files that have changed since the last time.
func (l Large) Measure(ctx context.Context, root string, skip []string, stamp string) (codemetrics.Result, error) {
	kept := l.load(root)
	result, err := codemetrics.MeasureProject(ctx, codemetrics.Project{
		Host: l.Host, Root: githost.Path(root), Skip: skip, ChangedDays: changedDays, Previous: &kept.Result,
		LowPriority: true,
	})
	if err != nil {
		return codemetrics.Result{}, err
	}
	l.save(root, kept, largeKept{stamp, result})
	return result, nil
}

func (l Large) path(root string) string {
	sum := sha256.Sum256([]byte(root))
	return filepath.Join(l.Dir, hex.EncodeToString(sum[:16])+".json")
}

// load is empty for a file that is missing, broken or of another format.
func (l Large) load(root string) largeKept {
	var k largeKept
	if l.Dir == "" || store.ReadState(l.path(root), largeFormat, &k) != nil {
		return largeKept{}
	}
	return k
}

// save writes what is new. That it cannot be written costs only the time to measure again.
func (l Large) save(root string, before, now largeKept) {
	if l.Dir == "" {
		return
	}
	a, errA := json.Marshal(before)
	b, errB := json.Marshal(now)
	if errA == nil && errB == nil && string(a) == string(b) {
		return
	}
	if os.MkdirAll(l.Dir, 0o700) == nil {
		_ = store.WriteState(l.path(root), largeFormat, now)
	}
}
