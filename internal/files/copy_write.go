package files

import (
	"cmp"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/fileretry"
)

var (
	// ErrOtherKind refuses to put an entry in the place of one it cannot replace: a folder, a link where a folder
	// has to be, or a device.
	ErrOtherKind = errors.New("an entry of another kind has the name")
	// ErrNoRoom says that the disk or the share of the user is full.
	ErrNoRoom = errors.New("there is no room left")
	// ErrLargeFile says that the file system does not take files of this size.
	ErrLargeFile = errors.New("the file is too large for the file system")
	// ErrIncomplete refuses to finish a file of which not every byte has arrived.
	ErrIncomplete = errors.New("the file is not complete")
	// ErrMeanwhile says that what is to be replaced is not what it was when the copying began.
	ErrMeanwhile = errors.New("the entry of that name changed meanwhile")
	// ErrPresent says that the entry is there already, whole and as it should be.
	ErrPresent = errors.New("the entry is there already")

	errPart   = fmt.Errorf("%w: the part does not belong to the file", ErrUnfit)
	errTarget = fmt.Errorf("%w: not a usable target of a link", ErrUnfit)
)

// The name of a file that is on its way. Nothing else looks like it.
const (
	partPrefix = ".qcrew-copy-"
	partSuffix = ".tmp"
)

const (
	// maxGaps bounds the parts of a file that are missing between others.
	maxGaps   = 256
	maxTarget = 4096
)

// Arrival is an entry to be made below the folder of a tree. It comes from another machine, so nothing about it is
// trusted: its path leads through real folders only, and never out of the tree.
type Arrival struct {
	Path     string
	Size     int64
	Modified time.Time // zero if not known
	// Mode has the permissions of a new entry, which the system narrows as for any new one. The user can always
	// write to it. A replaced file keeps its own.
	Mode   fs.FileMode
	Target string // of a link
	// Replace takes the place of a file or a link. Folders are never replaced.
	Replace bool
	// Again asks for ErrPresent if an earlier try has made the entry already.
	Again bool
	// Original is the file of this machine that is copied, if it is one.
	Original *Original
}

// Sub opens the folder rel as a tree of its own, which nothing leaves.
func (t *Tree) Sub(rel string) (*Tree, error) {
	name, err := Check(rel)
	if err != nil {
		return nil, err
	}
	info, err := t.root.Stat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, ErrKind
	}
	root, err := t.root.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	return &Tree{root: root}, nil
}

// checkArrival returns the path of a new entry if this system can hold each of its names.
func checkArrival(rel string) (string, error) {
	if len(rel) > maxPath {
		return "", ErrName
	}
	for _, name := range strings.Split(rel, "/") {
		if name == "" || name == "." || name == ".." || strings.ContainsRune(name, 0) {
			return "", ErrOutside
		}
		if !usableName(name, runtime.GOOS == "windows") {
			return "", ErrName
		}
	}
	return Check(rel)
}

// there returns the entry that has the name, nil for none. The folders above it have to be real ones.
func (t *Tree) there(name string) (fs.FileInfo, error) {
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		if info, err := t.root.Lstat(dir); err != nil {
			return nil, err
		} else if !info.IsDir() {
			return nil, ErrOtherKind
		}
	}
	info, err := t.root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return info, err
}

// MakeFolder makes the folder of a, or leaves the one that is there as it is.
func (t *Tree) MakeFolder(a Arrival) (made bool, err error) {
	name, err := checkArrival(a.Path)
	if err != nil {
		return false, err
	}
	writes.Lock()
	defer writes.Unlock()
	old, err := t.there(name)
	switch {
	case err != nil:
		return false, copyError(err)
	case old == nil:
		return true, copyError(t.root.Mkdir(name, a.Mode.Perm()|0o700))
	case !old.IsDir():
		return false, ErrOtherKind
	}
	return false, nil
}

// StampFolder sets the time of a folder, once everything is in it.
func (t *Tree) StampFolder(a Arrival) error {
	name, err := checkArrival(a.Path)
	if err != nil {
		return err
	}
	old, err := t.there(name)
	if err != nil {
		return copyError(err)
	}
	if old == nil || !old.IsDir() {
		return ErrOtherKind
	}
	return copyError(t.root.Chtimes(name, time.Time{}, a.Modified))
}

// MakeLink makes the link of a. Where it leads does not matter, for nothing here follows it.
func (t *Tree) MakeLink(a Arrival) error {
	name, err := checkArrival(a.Path)
	if err != nil {
		return err
	}
	if a.Target == "" || len(a.Target) > maxTarget || strings.ContainsRune(a.Target, 0) || !utf8.ValidString(a.Target) {
		return errTarget
	}
	writes.Lock()
	defer writes.Unlock()
	old, err := t.there(name)
	if err != nil {
		return copyError(err)
	}
	target := filepath.FromSlash(a.Target)
	if old == nil {
		return copyError(t.root.Symlink(target, name))
	}
	if is, err := t.root.Readlink(name); a.Again && err == nil && slashed(is) == a.Target {
		return ErrPresent
	}
	if err := t.replaceable(name, old, a.Replace); err != nil {
		return err
	}
	tmp := partName(name)
	if err := t.root.Symlink(target, tmp); err != nil {
		return copyError(err)
	}
	if err = t.swap(tmp, name, old); err != nil {
		_ = t.root.Remove(tmp)
	}
	return copyError(err)
}

// swap renames tmp to name, where old is.
func (t *Tree) swap(tmp, name string, old fs.FileInfo) error {
	info, err := t.root.Lstat(tmp)
	if err != nil {
		return err
	}
	// There a link to a folder counts as a folder, which a rename neither replaces nor puts in the place of a file.
	if runtime.GOOS == "windows" && !(old.Mode().IsRegular() && info.Mode().IsRegular()) {
		return t.replaceEntry(tmp, name, info, old)
	}
	return t.root.Rename(tmp, name)
}

func partName(name string) string {
	return path.Join(path.Dir(name), partPrefix+rand.Text()+partSuffix)
}

// replaceable refuses to replace old, which has the name.
func (t *Tree) replaceable(name string, old fs.FileInfo, replace bool) error {
	kind := kindOf(old)
	switch {
	case kind != KindFile && kind != KindLink:
		return ErrOtherKind
	case !replace:
		return ErrExists
	case kind == KindFile:
		return copyError(t.writable(name, old))
	}
	return nil
}

// span is a part of a file, without the byte at to.
type span struct{ from, to int64 }

// Incoming is a file on its way. It has a name of its own beside its place until Commit. Its methods may be called
// from several goroutines.
type Incoming struct {
	t    *Tree
	name string
	tmp  string
	a    Arrival
	old  fs.FileInfo // what it replaces, or nil
	// keeps says that it gets the rights of the file it replaces. One that moves here brings its own.
	keeps bool
	id    string // see Name

	use sync.RWMutex // held to read while a part is written
	f   *os.File     // nil once it is over

	mu    sync.Mutex
	wrong error  // the first one, after which nothing helps
	have  []span // what has arrived, in order, with a gap between any two
}

// Begin starts the file of a. The tree has to stay open until Commit or Discard.
func (t *Tree) Begin(a Arrival) (*Incoming, error) {
	name, err := checkArrival(a.Path)
	if err != nil {
		return nil, err
	}
	if a.Size < 0 {
		return nil, errPart
	}
	old, err := t.there(name)
	if err != nil {
		return nil, copyError(err)
	}
	if old != nil {
		if err := t.replaceBy(name, old, a); err != nil {
			return nil, err
		}
	}
	in := &Incoming{t: t, name: name, tmp: partName(name), a: a, old: old, keeps: a.Original == nil && old != nil && old.Mode().IsRegular()}
	mode := a.Mode.Perm() | 0o600
	if in.keeps {
		mode = 0o600 // until it gets the rights of the old one
	}
	if err := fault("create"); err != nil {
		return nil, copyError(err)
	}
	if in.f, err = t.root.OpenFile(in.tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode); err != nil {
		return nil, copyError(err)
	}
	if err := in.prepare(); err != nil {
		in.Discard()
		return nil, copyError(err)
	}
	return in, nil
}

// prepare gives the file its size, so parts of zeros need not be written, and the owner and access list of what
// it replaces.
func (in *Incoming) prepare() error {
	if in.a.Size > 0 {
		if err := in.f.Truncate(in.a.Size); errors.Is(err, syscall.EINVAL) {
			return ErrLargeFile
		} else if err != nil {
			return err
		}
	}
	if !in.keeps {
		return nil
	}
	if err := keepOwner(in.f, in.old); err != nil {
		return err
	}
	from, err := in.t.root.Open(in.name)
	if err != nil {
		return err
	}
	defer func() { _ = from.Close() }()
	if err := fault("attributes"); err != nil {
		return err
	}
	return keepAttributes(in.f, from)
}

// Write puts data at offset. Parts may come in any order, but none twice.
func (in *Incoming) Write(data []byte, offset int64) error {
	return in.part(offset, int64(len(data)), func() error {
		_, err := in.f.WriteAt(data, offset)
		return err
	})
}

// Zeros is Write for size bytes that are zero. They become a hole where the system knows that.
func (in *Incoming) Zeros(size, offset int64) error {
	return in.part(offset, size, func() error { return nil })
}

func (in *Incoming) part(offset, size int64, write func() error) error {
	in.use.RLock()
	defer in.use.RUnlock()
	if in.f == nil {
		return in.over()
	}
	if size < 1 || offset < 0 || size > in.a.Size || offset > in.a.Size-size {
		return errPart
	}
	err := fault("write")
	if err == nil {
		err = write()
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	if err != nil {
		in.wrong = cmp.Or(in.wrong, copyError(err))
		return in.wrong
	}
	if !in.arrived(span{offset, offset + size}) {
		in.wrong = errPart
	}
	return in.wrong
}

// arrived notes a part, unless some of it was there already. The caller holds mu.
func (in *Incoming) arrived(p span) bool {
	i, _ := slices.BinarySearchFunc(in.have, p, func(a, b span) int { return cmp.Compare(a.from, b.from) })
	if i > 0 && in.have[i-1].to > p.from || i < len(in.have) && in.have[i].from < p.to || len(in.have) > maxGaps {
		return false
	}
	end := i
	if i > 0 && in.have[i-1].to == p.from {
		i--
		p.from = in.have[i].from
	}
	if end < len(in.have) && in.have[end].from == p.to {
		p.to = in.have[end].to
		end++
	}
	in.have = slices.Replace(in.have, i, end, p)
	return true
}

// complete reports whether every byte has arrived.
func (in *Incoming) complete() bool {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.wrong == nil && (in.a.Size == 0 || slices.Equal(in.have, []span{{0, in.a.Size}}))
}

// over is why there is no file any more.
func (in *Incoming) over() error {
	in.mu.Lock()
	defer in.mu.Unlock()
	return cmp.Or(in.wrong, errPart)
}

// Discard gives the file up. After Commit it does nothing.
func (in *Incoming) Discard() {
	in.use.Lock()
	defer in.use.Unlock()
	if in.f != nil {
		in.drop()
	}
}

func (in *Incoming) drop() {
	_ = in.f.Close()
	in.f = nil
	_ = fileretry.Do(func() error { return in.t.root.Remove(in.tmp) }, retry)
}

// Commit gives the file its name, whole or not at all. A file that is not complete, or cannot get the name, is gone.
func (in *Incoming) Commit() error {
	in.use.Lock()
	defer in.use.Unlock()
	if in.f == nil {
		return in.over()
	}
	err := in.finish()
	if err == nil {
		in.f = nil
		return nil
	}
	in.drop()
	return copyError(err)
}

func (in *Incoming) finish() error {
	if !in.complete() {
		return cmp.Or(in.wrong, ErrIncomplete)
	}
	steps := []struct {
		name string
		do   func() error
	}{
		{"chmod", func() error {
			if !in.keeps {
				return nil
			}
			return keepMode(in.f, in.old)
		}},
		// Small new files are left to the system: a loss of power costs no content that was there before.
		{"sync", func() error {
			if in.old == nil && in.a.Size < syncFrom {
				return nil
			}
			return in.f.Sync()
		}},
		{"close", func() error {
			in.id = in.identify()
			return in.f.Close()
		}},
	}
	for _, s := range steps {
		if err := fault(s.name); err != nil {
			return err
		}
		if err := s.do(); err != nil {
			return err
		}
	}
	writes.Lock()
	defer writes.Unlock()
	if err := fileretry.Do(in.take, retry); err != nil {
		return err
	}
	// Only now: an old time on the temporary name would make it look like a leftover, see Sweep.
	if !in.a.Modified.IsZero() {
		_ = in.t.root.Chtimes(in.name, time.Time{}, in.a.Modified) // no reason to lose the content
	}
	return nil
}

// syncFrom is the size from which on a new file is written to the disk before it gets its name.
const syncFrom = 1 << 20

// take gives the file its name, if what has the name is still what was there at the beginning.
func (in *Incoming) take() error {
	now, err := in.t.there(in.name)
	if err != nil {
		return err
	}
	if err := fault("rename"); err != nil {
		return err
	}
	switch {
	case in.old == nil && now != nil:
		return ErrExists
	case in.old == nil:
		info, err := in.t.root.Lstat(in.tmp)
		if err != nil {
			return err
		}
		return in.t.move(in.tmp, in.name, info)
	case now == nil || !os.SameFile(in.old, now) || sizeAndTime(in.old) != sizeAndTime(now):
		return ErrMeanwhile
	}
	return in.t.swap(in.tmp, in.name, in.old)
}

// copyError tells apart what the system says about a new entry.
func copyError(err error) error {
	switch {
	case err == nil:
		return nil
	case slices.ContainsFunc(noRoom, func(e error) bool { return errors.Is(err, e) }):
		return ErrNoRoom
	case slices.ContainsFunc(tooLarge, func(e error) bool { return errors.Is(err, e) }):
		return ErrLargeFile
	case slices.ContainsFunc(badName, func(e error) bool { return errors.Is(err, e) }):
		return ErrName
	}
	return changeError(err)
}
