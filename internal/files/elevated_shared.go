package files

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// ErrShared says that somebody else may put a link into the way of a change with more rights.
var ErrShared = errors.New("others may write in a folder on the way")

// Why a folder is Shared.
const (
	SharedOwner    = "owner"    // it belongs to Who
	SharedEveryone = "everyone" // everyone may write there
	SharedGroup    = "group"    // the group Who may write there
	SharedEntry    = "entry"    // others may write there, and the entry to change belongs to Who, who may replace it
	SharedUnknown  = "unknown"  // it cannot be found out
)

// Shared is a folder in which somebody beside root and the user of this process may write.
type Shared struct{ Dir, Why, Who string }

// SharedError refuses a change until Confirm has all of Folders. Nothing is changed.
type SharedError struct{ Folders []Shared }

func (e *SharedError) Error() string { return ErrShared.Error() + ": " + e.Folders[0].Dir }
func (e *SharedError) Unwrap() error { return ErrShared }

// Way is a path that a change takes, from the top of the file system.
type Way struct {
	Path   string
	Follow bool // a link at the end counts for what it leads to, and a folder there is one that gets or loses entries
	Deep   bool // the change also reaches all that the folder there holds
}

// sharing knows who else may write in a folder, and which of them the person has confirmed.
type sharing struct {
	me    int
	group func(ctx context.Context, gid int) bool // whether somebody else is in it

	mu        sync.Mutex
	confirmed map[string]bool
	groups    map[int]bool // the answers of group since the last Guard
}

func newSharing() *sharing {
	return &sharing{me: os.Geteuid(), group: groupOfOthers, confirmed: map[string]bool{}}
}

// Confirm lets changes go through the folders dirs until the service ends, although others may write there.
func (e *Elevated) Confirm(dirs []string) {
	e.shared.mu.Lock()
	defer e.shared.mu.Unlock()
	for _, dir := range dirs {
		e.shared.confirmed[dir] = true
	}
}

// Guard returns a SharedError with every folder on the ways that is Shared and not confirmed. A change calls it for all
// its ways before it begins. What it does afterwards is held against the same rules, see ElevatedAccess.
func (e *Elevated) Guard(ctx context.Context, ways ...Way) error {
	e.shared.mu.Lock()
	e.shared.groups = map[int]bool{}
	e.shared.mu.Unlock()
	l := &looking{files: e.files, sharing: e.shared, seen: map[string]*seen{}, found: map[string]Shared{}}
	for _, w := range ways {
		if err := l.along(ctx, w); err != nil {
			return err
		}
	}
	return sharedError(l.found)
}

func sharedError(found map[string]Shared) error {
	if len(found) == 0 {
		return nil
	}
	return &SharedError{slices.SortedFunc(maps.Values(found), func(a, b Shared) int { return cmp.Compare(a.Dir, b.Dir) })}
}

func (s *sharing) trusts(uid int) bool { return uid == 0 || uid == s.me }

// of says why the folder dir is shared, if it is and nobody has confirmed it. entry is what the change is about there,
// nil if nothing has the name yet or it is a folder that is looked at itself.
func (s *sharing) of(ctx context.Context, dir string, info fsys.Info, entry *fsys.Info) (Shared, bool) {
	s.mu.Lock()
	known := s.confirmed[dir]
	s.mu.Unlock()
	everyone := info.Mode&0o002 != 0
	switch {
	case known || !info.Mode.IsDir():
		return Shared{}, false
	case !s.trusts(info.UID):
		return Shared{dir, SharedOwner, userName(info.UID)}, true
	case !everyone && (info.Mode&0o020 == 0 || !s.others(ctx, info.GID)):
		return Shared{}, false
	case info.Mode&fs.ModeSticky != 0: // where only its owner can replace an entry
		if entry == nil || s.trusts(entry.UID) {
			return Shared{}, false
		}
		return Shared{dir, SharedEntry, userName(entry.UID)}, true
	case everyone:
		return Shared{dir, SharedEveryone, ""}, true
	}
	return Shared{dir, SharedGroup, groupName(info.GID)}, true
}

func (s *sharing) others(ctx context.Context, gid int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	is, known := s.groups[gid]
	if !known {
		is = s.group(ctx, gid)
		if s.groups == nil {
			s.groups = map[int]bool{}
		}
		s.groups[gid] = is
	}
	return is
}

// changes reports whether op writes, or reads what a change then writes elsewhere.
func changes(op fsys.Op) bool {
	return !slices.Contains([]fsys.Op{fsys.OpLstat, fsys.OpStat, fsys.OpList, fsys.OpReadLink}, op)
}

// among is Guard for a call on names, with what walk has found on the way to them. It finds what Guard could not know.
func (s *sharing) among(ctx context.Context, names []string, found map[string]*seen) error {
	out := map[string]Shared{}
	for _, name := range names {
		for at := name; at != "/"; at = path.Dir(at) {
			dir, on := found[path.Dir(at)]
			if !on {
				continue
			}
			var entry *fsys.Info
			if one := found[at]; at == name && one != nil {
				entry = &one.info
			}
			if one, is := s.of(ctx, path.Dir(at), dir.info, entry); is {
				out[one.Dir] = one
			}
		}
	}
	return sharedError(out)
}

// looking is one call of Guard.
type looking struct {
	*sharing
	files fsys.FS
	seen  map[string]*seen
	found map[string]Shared
}

// along looks at each folder on the way w, also at those that links lead through.
func (l *looking) along(ctx context.Context, w Way) error {
	at, links, rest := "/", 0, parts(w.Path)
	for len(rest) > 0 {
		name, up, end := path.Join(at, rest[0]), rest[0] == "..", len(rest) == 1
		rest = rest[1:]
		if up { // no link is behind at
			at = name
			continue
		}
		one, err := l.step(ctx, at, name, end && !w.Follow)
		if err != nil || one.err != nil {
			return err // the change says itself what is missing
		}
		switch link := one.info.Mode&fs.ModeSymlink != 0; {
		case link && (!end || w.Follow):
			if links++; links > maxLinks {
				return ErrLink
			}
			if path.IsAbs(one.info.Link) {
				at = "/"
			}
			rest = append(parts(one.info.Link), rest...)
		case !one.info.Mode.IsDir():
			return nil
		case end && w.Deep:
			return l.below(ctx, name, one.info)
		default:
			at = name
		}
	}
	if !w.Follow {
		return nil
	}
	return l.enter(ctx, at, &seen{err: fs.ErrNotExist}, false)
}

func parts(name string) []string {
	return slices.DeleteFunc(strings.Split(name, "/"), func(p string) bool { return p == "" || p == "." })
}

// step looks at the folder dir on the way to name in it. whole says that the change is about name itself.
func (l *looking) step(ctx context.Context, dir, name string, whole bool) (*seen, error) {
	one := l.look(ctx, name)
	if err := stopped(ctx, one.err); err != nil {
		return one, err
	}
	return one, l.enter(ctx, dir, one, whole || !one.info.Mode.IsDir())
}

func (l *looking) look(ctx context.Context, name string) *seen {
	one := l.seen[name]
	if one == nil {
		one = &seen{}
		one.info, one.err = l.files.Lstat(ctx, name)
		l.seen[name] = one
	}
	return one
}

// stopped is why nothing more can be found out, nil for any other err.
func stopped(ctx context.Context, err error) error {
	switch {
	case errors.Is(serviceError(err), ErrEnded):
		return ErrEnded
	case ctx.Err() != nil:
		return ErrUnfinished
	}
	return nil
}

// enter looks at the folder dir. next is what is there on the way, and whole says that the change is about that.
func (l *looking) enter(ctx context.Context, dir string, next *seen, whole bool) error {
	is := l.look(ctx, dir)
	if err := stopped(ctx, is.err); err != nil {
		return err
	}
	var entry *fsys.Info
	if whole && next.err == nil {
		entry = &next.info
	}
	if is.err != nil || next.err != nil && !missing(next.err) {
		l.unknown(dir)
	} else if one, shared := l.of(ctx, dir, is.info, entry); shared {
		l.found[dir] = one
	}
	return nil
}

func (l *looking) unknown(dir string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.confirmed[dir] {
		l.found[dir] = Shared{dir, SharedUnknown, ""}
	}
}

// below looks at the folder dir and at all folders it holds.
func (l *looking) below(ctx context.Context, dir string, info fsys.Info) error {
	l.seen[dir] = &seen{info: info}
	if err := l.enter(ctx, dir, &seen{err: fs.ErrNotExist}, false); err != nil {
		return err
	}
	entries, err := fsys.Entries(ctx, l.files, dir)
	if end := stopped(ctx, err); end != nil {
		return end
	}
	if err != nil && !missing(err) {
		l.unknown(dir)
	}
	for name, one := range entries {
		if one.Mode.IsDir() {
			err = l.below(ctx, path.Join(dir, name), one)
		} else {
			err = l.enter(ctx, dir, &seen{info: one}, true)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
