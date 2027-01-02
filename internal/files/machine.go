package files

import (
	"context"
	"errors"
	"path"
	"strings"
	"sync"

	"github.com/castrowithcee/qatlas-kit/filesearch"
	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/local"
)

// MachineTree is the whole machine below root, "/" but for tests, as the system goos has it. It reads through the open
// folder at root, on Windows through that of each drive. Network drives and system folders are left out. Close it.
func MachineTree(ctx context.Context, goos, root string) (ScanTree, error) {
	t := ScanTree{Root: root, GOOS: goos, Network: local.NetworkDrives}
	if goos == "windows" {
		d, err := device()
		if err != nil {
			return ScanTree{}, err
		}
		all := &drives{names: d.List, open: openDrive, opened: map[string]*drive{}}
		t.Files, t.close = pruned{FS: all, goos: goos, root: root}, all.close
		return t, nil
	}
	tree, err := Open(fsys.Native("", root))
	if err != nil {
		return ScanTree{}, err
	}
	access, err := tree.Access(ctx, false)
	if err != nil {
		return ScanTree{}, errors.Join(err, tree.Close())
	}
	t.Root, t.close = access.root, tree.Close // the root of a test may have a link on the way
	t.Files = pruned{FS: access, goos: goos, root: access.root}
	return t, nil
}

// Close releases what MachineTree has opened.
func (t ScanTree) Close() error {
	if t.close == nil {
		return nil
	}
	return t.close()
}

// drives are those of Windows as the folders of "/". A search only lists and opens, so nothing else is here.
type drives struct {
	fsys.FS // nil
	names   func(ctx context.Context, root string) (fsys.Listing, error)
	open    func(ctx context.Context, name string) (fsys.FS, func() error, error)

	mu     sync.Mutex
	opened map[string]*drive
}

// drive is the open folder of a drive. once keeps a slow one from holding up the others.
type drive struct {
	once  sync.Once
	files fsys.FS
	close func() error
	err   error
}

// openDrive opens the drive name, such as "C:".
func openDrive(ctx context.Context, name string) (fsys.FS, func() error, error) {
	tree, err := Open(name + `\`)
	if err != nil {
		return nil, nil, err
	}
	access, err := tree.Access(ctx, false)
	if err != nil {
		return nil, nil, errors.Join(err, tree.Close())
	}
	return access, tree.Close, nil
}

// at is the way to name through its drive.
func (d *drives) at(ctx context.Context, op fsys.Op, name string) (fsys.FS, error) {
	letter, _, _ := strings.Cut(strings.TrimPrefix(name, "/"), "/")
	d.mu.Lock()
	one := d.opened[letter]
	if one == nil {
		one = &drive{}
		d.opened[letter] = one
	}
	d.mu.Unlock()
	one.once.Do(func() { one.files, one.close, one.err = d.open(ctx, letter) })
	return one.files, refusal(op, name, one.err)
}

// close releases all drives. The search has ended by then.
func (d *drives) close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	var all error
	for _, one := range d.opened {
		if one.close != nil {
			all = errors.Join(all, one.close())
		}
	}
	return all
}

// Can implements fsys.FS.
func (d *drives) Can(c fsys.Capability) bool { return c == fsys.WindowsNames }

// List implements fsys.FS.
func (d *drives) List(ctx context.Context, name string) (fsys.Listing, error) {
	if name == "/" {
		return d.names(ctx, name)
	}
	files, err := d.at(ctx, fsys.OpList, name)
	if err != nil {
		return nil, err
	}
	return files.List(ctx, name)
}

// Open implements fsys.FS.
func (d *drives) Open(ctx context.Context, name string) (fsys.File, error) {
	files, err := d.at(ctx, fsys.OpOpen, name)
	if err != nil {
		return nil, err
	}
	return files.Open(ctx, name)
}

// ScanTree is the folder dir of the Tree, which is read through the open folder. Hits name show as their root.
func (t *Tree) ScanTree(ctx context.Context, dir, show string) (ScanTree, error) {
	access, err := t.Access(ctx, false)
	if err != nil {
		return ScanTree{}, err
	}
	at, err := access.Folder(dir)
	if err != nil {
		return ScanTree{}, err
	}
	return ScanTree{Files: access, Root: at, Show: show, Dir: dir}, nil
}

// systemFolders are those without files of a person, and on macOS the second way to all of them.
func systemFolders(goos string) []string {
	switch goos {
	case "windows":
		return nil
	case "darwin":
		return []string{"/dev", "/System/Volumes"}
	}
	return append(filesearch.System(), "/run")
}

// leftOut reports whether rel, relative to the top of the machine, is a system folder. Removable drives can be
// mounted below /run.
func leftOut(goos, rel string) bool {
	if path.Dir(rel) == "run" && goos != "windows" && goos != "darwin" {
		return rel != "run/media" && rel != "run/mnt"
	}
	for _, at := range systemFolders(goos) {
		if at != "/run" && rel == strings.TrimPrefix(at, "/") {
			return true
		}
	}
	return false
}

// pruned lists the machine without its system folders.
type pruned struct {
	fsys.FS
	goos, root string
}

// List implements fsys.FS.
func (p pruned) List(ctx context.Context, name string) (fsys.Listing, error) {
	l, err := p.FS.List(ctx, name)
	if err != nil {
		return nil, err
	}
	rel := strings.TrimPrefix(strings.TrimPrefix(name, strings.TrimSuffix(p.root, "/")), "/")
	return prunedListing{Listing: l, goos: p.goos, rel: rel}, nil
}

type prunedListing struct {
	fsys.Listing
	goos, rel string
}

// Next implements fsys.Listing.
func (l prunedListing) Next(ctx context.Context) ([]fsys.Info, error) {
	part, err := l.Listing.Next(ctx)
	kept := make([]fsys.Info, 0, len(part))
	for _, info := range part {
		if !info.Mode.IsDir() || !leftOut(l.goos, path.Join(l.rel, info.Name)) {
			kept = append(kept, info)
		}
	}
	return kept, err
}
