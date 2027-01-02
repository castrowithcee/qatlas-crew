package files

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	// ErrChanged says that a file is not the one that was found, or became another one while it was read.
	ErrChanged = errors.New("the file changed while it was read")
	// ErrSpecial leaves out sockets, pipes and devices.
	ErrSpecial = errors.New("not a file, a folder or a link")

	// ErrUnfit is every other reason that an entry cannot be described to another machine or made here.
	ErrUnfit = errors.New("the entry cannot be copied")

	errBrokenName = fmt.Errorf("%w: the name is not valid text", ErrUnfit)
	errCrowded    = fmt.Errorf("%w completely: the folder holds too many entries", ErrUnfit)
	errDeep       = fmt.Errorf("%w: the path is too long", ErrUnfit)
)

const (
	// maxWalked bounds the entries of one folder that Walk looks at.
	maxWalked = 1 << 20
	maxPath   = 32 << 10
)

// Walked is an entry that Walk came across.
type Walked struct {
	Index int    // of the path asked for
	Path  string // below that path, "" for the entry it names itself
	Kind  Kind
	// Size and Revision are those of a file. ReadPart takes the revision.
	Size     int64
	Revision string
	Modified time.Time
	Mode     fs.FileMode // the permissions
	Target   string      // of a link, with "/" between the names
	// Problem says why the entry, or what a folder holds, cannot be read.
	Problem error
}

// Place is where a Walk goes on. The path is as the system has it, also where it is not valid text.
type Place struct {
	Index int
	Path  string
}

// Walk finds the entries paths and all that is below them, each folder before what it holds, and follows no link.
// It starts at the place from and ends with the first entry that found refuses, whose place it returns. It
// remembers nothing in between, so what changes meanwhile is found or missed.
func (t *Tree) Walk(ctx context.Context, paths []string, from Place, found func(Walked) bool) (*Place, error) {
	tooLarge := t.tooLargeToCopy(ctx, paths)
	for i := from.Index; i < len(paths); i++ {
		w := walk{t: t, ctx: ctx, index: i, top: paths[i], found: found, describe: t.describe, names: t.names, from: fromSorted}
		var skip []string
		if i == from.Index && from.Path != "" {
			skip = strings.Split(from.Path, "/")
		}
		var err error
		if archive, _, ok := t.split(w.top, false); ok {
			err = w.walkArchive(archive, skip, tooLarge)
		} else {
			err = w.visit("", skip)
		}
		if errors.Is(err, errRefused) {
			return &Place{Index: i, Path: w.stopped}, nil
		} else if err != nil {
			return nil, err
		}
	}
	return nil, nil
}

var errRefused = errors.New("refused")

type walk struct {
	t       *Tree
	ctx     context.Context
	index   int
	top     string
	found   func(Walked) bool
	stopped string
	// describe and names look at an entry and into a folder, on the disk or in an archive.
	describe func(rel string) Walked
	names    func(rel string) ([]string, error)
	// from is what of the names of a folder is left from the one at on, where a walk goes on.
	from func(names []string, at string) []string
}

// visit reports the entry rel and what is below it, without what comes before the names skip.
func (w *walk) visit(rel string, skip []string) error {
	if err := w.ctx.Err(); err != nil {
		return err
	}
	full := w.top
	if rel != "" {
		full = join(w.top, rel)
	}
	e := w.describe(full)
	e.Index, e.Path = w.index, strings.ToValidUTF8(rel, "\uFFFD")
	if !utf8.ValidString(rel) {
		e.Kind, e.Problem = KindOther, errBrokenName
	}
	var names []string
	if e.Kind == KindDir {
		names, e.Problem = w.names(full)
	}
	if len(skip) == 0 && !w.found(e) {
		w.stopped = rel
		return errRefused
	}
	if len(skip) > 0 {
		names = w.from(names, skip[0])
	}
	for _, name := range names {
		var rest []string
		if len(skip) > 0 && name == skip[0] {
			rest = skip[1:]
		}
		if err := w.visit(join(rel, name), rest); err != nil {
			return err
		}
	}
	return nil
}

// fromSorted is what of the sorted names is left from at on, which need not be there any more.
func fromSorted(names []string, at string) []string {
	i, _ := slices.BinarySearch(names, at)
	return names[i:]
}

// describe describes the entry rel itself.
func (t *Tree) describe(rel string) Walked {
	e := Walked{Kind: KindOther}
	if rel == "" {
		e.Problem = ErrRoot
		return e
	}
	name, err := Check(rel)
	if err == nil && len(rel) > maxPath {
		err = errDeep
	}
	if err != nil {
		e.Problem = err
		return e
	}
	info, err := t.root.Lstat(name)
	if err != nil {
		e.Problem = err
		return e
	}
	e.Modified, e.Mode = info.ModTime(), info.Mode().Perm()
	if runtime.GOOS == "windows" && info.IsDir() { // the mark for read-only means something else there
		e.Mode |= 0o222
	}
	switch mode := info.Mode(); {
	case mode.IsDir():
		e.Kind = KindDir
	case mode.IsRegular():
		e.Kind, e.Size, e.Revision = KindFile, info.Size(), sizeAndTime(info)
	case mode&(fs.ModeSymlink|fs.ModeIrregular) != 0:
		target, err := t.root.Readlink(name)
		switch {
		case err != nil && mode&fs.ModeSymlink == 0:
			e.Problem = ErrSpecial
		case err != nil:
			e.Problem = err
		case !utf8.ValidString(target):
			e.Problem = errBrokenName
		default:
			e.Kind, e.Target = KindLink, slashed(target)
		}
	default:
		e.Problem = ErrSpecial
	}
	return e
}

// names lists the folder rel in order, without what is only on its way there.
func (t *Tree) names(rel string) ([]string, error) {
	f, _, err := t.open(rel, true)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	names, err := f.Readdirnames(maxWalked)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	err = nil
	if len(names) == maxWalked {
		err = errCrowded
	}
	names = slices.DeleteFunc(names, func(n string) bool {
		return strings.HasPrefix(n, partPrefix) && strings.HasSuffix(n, partSuffix)
	})
	slices.Sort(names)
	return names, err
}

// sizeAndTime changes with every change of the file that the system tells apart.
func sizeAndTime(info fs.FileInfo) string { return stamp(info.Size(), info.ModTime()) }

func stamp(size int64, modified time.Time) string {
	return fmt.Sprintf("%d-%d", size, modified.UnixNano())
}

// ReadPart reads size bytes from offset on of the file rel, which Walk has found with this revision. If it is no
// longer that file, also right after the reading, the error is ErrChanged.
func (t *Tree) ReadPart(rel, revision string, offset int64, size int) ([]byte, error) {
	if archive, inner, ok := t.split(rel, false); ok {
		return t.readArchivePart(archive, inner, revision, offset, size)
	}
	name, err := Check(rel)
	if err != nil {
		return nil, err
	}
	// A link that has taken the place is not followed.
	if info, err := t.root.Lstat(name); errors.Is(err, fs.ErrNotExist) || err == nil && !info.Mode().IsRegular() {
		return nil, ErrChanged
	}
	f, info, err := t.open(rel, false)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	if sizeAndTime(info) != revision || offset < 0 || offset+int64(size) > info.Size() {
		return nil, ErrChanged
	}
	data := make([]byte, size)
	if size > 0 {
		if n, err := f.ReadAt(data, offset); n < size {
			return nil, cmp.Or(notEnd(err), ErrChanged)
		}
	}
	if err := fault("read"); err != nil {
		return nil, err
	}
	if info, err = f.Stat(); err != nil || sizeAndTime(info) != revision {
		return nil, ErrChanged
	}
	return data, nil
}

func notEnd(err error) error {
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

// Taken is what has a name in the folder of a tree.
type Taken struct {
	Kind Kind // "" if the name is free
	// Free is another name like it that is free.
	Free string
}

// maxNumbers bounds the search for a free name.
const maxNumbers = 10_000

// Free looks for the names in the folder of the tree. No two free names are the same, also where the system does
// not tell upper from lower case.
func (t *Tree) Free(names []string) []Taken {
	out, used := make([]Taken, len(names)), map[string]bool{}
	for _, name := range names {
		used[strings.ToLower(name)] = true
	}
	for i, name := range names {
		if _, err := checkArrival(name); err != nil || strings.Contains(name, "/") {
			continue // refused when it is written
		}
		info, err := t.root.Lstat(name)
		folder := err == nil && info.IsDir()
		if err == nil {
			out[i].Kind = kindOf(info.Mode())
		}
		for n := 2; n < maxNumbers; n++ {
			try := numbered(name, n, folder)
			if _, err := t.root.Lstat(try); errors.Is(err, fs.ErrNotExist) && !used[strings.ToLower(try)] {
				out[i].Free, used[strings.ToLower(try)] = try, true
				break
			}
		}
	}
	return out
}

func kindOf(mode fs.FileMode) Kind {
	switch {
	case mode.IsDir():
		return KindDir
	case mode.IsRegular():
		return KindFile
	case mode&(fs.ModeSymlink|fs.ModeIrregular) != 0:
		return KindLink
	}
	return KindOther
}

// numbered puts n behind the name, for a file before its ending.
func numbered(name string, n int, folder bool) string {
	end := path.Ext(name)
	if folder || end == name || len(end) > 32 {
		end = ""
	}
	stem := strings.TrimSuffix(name, end)
	end = fmt.Sprintf(" %d%s", n, end)
	if room := maxName - len(end); len(stem) > room {
		stem = strings.ToValidUTF8(stem[:room], "")
	}
	return stem + end
}
