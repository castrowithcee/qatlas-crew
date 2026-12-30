package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/fileops"
	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/jobs"
	"github.com/castrowithcee/qatlas-kit/trash"
)

// ErrNoOrigin says that an entry cannot go back since the trash has no place for it.
var ErrNoOrigin = errors.New("the trash does not say where it was")

// Trashed is an entry of the trash of the user. Name and From may have been written by somebody else, such as on a
// disk that was lent.
type Trashed struct {
	Shown
	Name    string
	Kind    Kind
	Deleted time.Time // zero if unknown
	item    trash.Item
}

// Shown names an entry of the trash as it was listed. An entry that is another one by now, or came from another place,
// has another ID.
type Shown struct {
	ID string
	// From is where the entry was, as the system writes it. It is empty if the trash does not say, and not exact if it
	// is not valid UTF-8.
	From string
	// Root says that it lies in the trash of root, see Elevated.
	Root bool
}

// ListTrash returns what the trashes of the user on this machine hold, the newest first.
func ListTrash(ctx context.Context) ([]Trashed, error) {
	files, err := device()
	if err != nil {
		return nil, err
	}
	items, err := fileops.Trashed(ctx, files, true)
	if err != nil {
		return nil, err
	}
	return trashed(items), nil
}

func trashed(items []trash.Item) []Trashed {
	out := make([]Trashed, len(items))
	for i, item := range items {
		t := Trashed{Shown: Shown{ID: shownID(item), Root: item.Root}, Name: path.Base(item.Path), Kind: kindOf(item.State.Mode),
			Deleted: item.Deleted, item: item}
		if item.From != "" {
			t.Name, t.From = path.Base(item.From), shownText(fsys.Native("", item.From))
		}
		t.Name = shownText(t.Name)
		out[i] = t
	}
	return out
}

func shownText(s string) string { return strings.ToValidUTF8(s, "\uFFFD") }

func shownID(item trash.Item) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%q %q %d %d %d %d", item.Path, item.From, item.Deleted.Unix(),
		item.State.Mode.Type(), item.State.Size, item.State.ModTime.UnixNano()))
	return hex.EncodeToString(sum[:16])
}

// find returns the entry of all that was shown as s.
func find(all []Trashed, s Shown) (trash.Item, error) {
	i := slices.IndexFunc(all, func(t Trashed) bool { return t.Shown == s })
	if i < 0 {
		return trash.Item{}, ErrBinned
	}
	return all[i].item, nil
}

// Restore moves the entry s of the trash back to the place that was shown. A file whose place another file has goes
// beside that, and beside is its path there. It overwrites nothing, makes no folder, and no link leads it elsewhere.
func Restore(ctx context.Context, s Shown) (beside string, err error) {
	all, err := ListTrash(ctx)
	if err != nil {
		return "", err
	}
	item, err := find(all, s)
	if err != nil {
		return "", err
	}
	if item.From == "" {
		return "", ErrNoOrigin
	}
	writes.Lock()
	defer writes.Unlock()
	dir := path.Dir(item.From)
	tree, err := Open(fsys.Native("", dir))
	if errors.Is(err, ErrKind) {
		return "", ErrNoFolder
	}
	if err != nil {
		return "", undoError(err, false)
	}
	defer func() { _ = tree.Close() }()
	ctx, stop := context.WithTimeout(ctx, undoTime)
	defer stop()
	a, err := tree.Access(ctx, true)
	if err != nil {
		return "", err
	}
	// The access looks right before the move whether the folder that was opened is still at this path.
	if real, err := fsys.RealPath(ctx, a.files, dir); err != nil {
		return "", undoError(err, false)
	} else if real != dir || a.root != dir {
		return "", ErrLink
	}
	if err = restore(ctx, a, item); !errors.Is(err, ErrTaken) || item.State.Mode.IsDir() {
		return "", err
	}
	there := tree.Free([]string{path.Base(item.From)})[0]
	if there.Kind == KindDir || there.Free == "" {
		return "", ErrTaken
	}
	item.From = path.Join(dir, there.Free)
	if err = restore(ctx, a, item); err != nil {
		return "", err
	}
	return shownText(fsys.Native("", item.From)), nil
}

func restore(ctx context.Context, way fsys.FS, item trash.Item) error {
	return ended(finished(ctx, fileops.NewRestoration(fileops.RestoreSpec{
		Items:   []trash.Item{item},
		Connect: func(context.Context, string) (fsys.FS, error) { return way, nil },
	}).Run))
}

// ended is why a job about one entry of the trash has not done its work, else nil.
func ended(status jobs.Status) error {
	switch {
	case status.State == jobs.Done:
		return nil
	case len(status.Failures) == 0:
		return errors.Join(serviceError(status.Err), ErrUnfinished)
	case errors.Is(status.Failures[0].Err, fsys.ErrUnsupported):
		return ErrApart
	}
	return undoError(status.Failures[0].Err, false)
}

// Erase deletes the entries which of the trash for good, and returns for each why it stays. It deletes a link and never
// what that leads to. Whoever calls it has asked the user.
func Erase(ctx context.Context, which []Shown) []error {
	out := make([]error, len(which))
	all, err := ListTrash(ctx)
	known := map[Shown]trash.Item{}
	for _, t := range all {
		known[t.Shown] = t.item
	}
	bins := map[string]*Access{}
	defer func() {
		for _, a := range bins {
			_ = a.tree.Close()
		}
	}()
	for i, s := range which {
		item, there := known[s]
		switch {
		case err != nil:
			out[i] = err
		case !there:
			out[i] = ErrBinned
		case ctx.Err() != nil:
			out[i] = ErrUnfinished
		default:
			if bins[item.Dir] == nil {
				a, err := openBin(ctx, item.Dir)
				if err != nil {
					out[i] = err
					continue
				}
				bins[item.Dir] = a
			}
			out[i] = eraseWith(ctx, bins[item.Dir], item)
		}
	}
	return out
}

// openBin opens the trash dir as a folder that nothing leads out of.
func openBin(ctx context.Context, dir string) (*Access, error) {
	at := fsys.Native("", dir)
	tree, err := Open(at)
	if err != nil {
		return nil, undoError(err, false)
	}
	a, err := tree.Access(ctx, false)
	if err == nil {
		var now fs.FileInfo
		if now, err = os.Lstat(at); err == nil && !os.SameFile(now, a.info) {
			err = ErrLink
		}
	}
	if err != nil {
		_ = tree.Close()
		return nil, err
	}
	a.root = dir // as the entries name it, also below a home folder that is a link
	return a, nil
}

func eraseWith(ctx context.Context, way fsys.FS, item trash.Item) error {
	now, err := way.Lstat(ctx, item.Path)
	if errors.Is(err, fsys.ErrDisconnected) {
		return ErrEnded
	}
	if err != nil {
		return ErrBinned
	}
	was := item.State
	if now.Mode.Type() != was.Mode.Type() || now.Size != was.Size || !now.ModTime.Equal(was.ModTime) {
		return ErrBinned
	}
	return ended(finished(ctx, fileops.NewErasure("", []trash.Item{item},
		func(context.Context, string) (fsys.FS, error) { return way, nil }).Run))
}
