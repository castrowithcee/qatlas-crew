package files

import (
	"context"
	"path"
	"strings"

	"github.com/castrowithcee/qatlas-kit/filesearch"
	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/local"
)

// MachineTree is the whole machine below root, "/" but for tests, as the system goos has it. On Windows "/" lists the
// drives. Network drives and system folders are left out.
func MachineTree(goos, root string) (ScanTree, error) {
	d, err := device()
	if err != nil {
		return ScanTree{}, err
	}
	return ScanTree{Files: pruned{FS: d, goos: goos, root: root}, Root: root, GOOS: goos, Network: local.NetworkDrives}, nil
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
