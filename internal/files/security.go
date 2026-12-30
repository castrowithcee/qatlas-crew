package files

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/castrowithcee/qatlas-kit/fileops"
	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/winacl"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

// Why the owner, the attributes and the access list of an entry of Windows stay as they are, beside ErrSince.
var (
	ErrNoAccessList = errors.New("the file system keeps no access lists")
	ErrOtherRights  = errors.New("the file system would keep these rights in another way")
)

// EntrySecurity is what Windows keeps about who may do what with an entry.
type EntrySecurity struct {
	fileops.Described
	Kind Kind
	// Revision names this state for a SecurityOrder.
	Revision string
}

// ReadSecurity returns those of the entries rels themselves, also of links, and the names of the accounts in them by
// SID. One that cannot be read has an Err.
func ReadSecurity(ctx context.Context, way PermissionsWay, rels []string) ([]EntrySecurity, map[string]string, error) {
	out := make([]EntrySecurity, len(rels))
	var paths []string
	var places []int
	for i, rel := range rels {
		at, err := way.Path(rel)
		if err != nil {
			out[i].Err = transferError(err)
			continue
		}
		paths, places = append(paths, at), append(places, i)
	}
	stored := &storedStates{FS: way, by: map[string]fsys.Security{}}
	all, names, err := fileops.Describe(ctx, stored, paths)
	if all == nil && err != nil {
		return nil, nil, err
	}
	for i, d := range all {
		e := EntrySecurity{Described: d, Kind: KindFile, Revision: revisionOf(stored.by[paths[i]])}
		switch {
		case d.Err != nil:
			e.Err = transferError(d.Err)
		case d.Security.Link:
			e.Kind = KindLink
		case d.Security.Folder:
			e.Kind = KindDir
		}
		out[places[i]] = e
	}
	return out, names, nil // an account without a name goes by its SID
}

// storedStates remembers what an entry had when it was read first. The kit then marks what comes from the folder.
type storedStates struct {
	fsys.FS
	mu sync.Mutex
	by map[string]fsys.Security
}

// Security implements fsys.FS.
func (s *storedStates) Security(ctx context.Context, name string) (fsys.Security, error) {
	is, err := s.FS.Security(ctx, name)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, known := s.by[name]; !known && err == nil {
		s.by[name] = is
	}
	return is, err
}

func revisionOf(s fsys.Security) string {
	return hashOf(fmt.Appendf(nil, "%s %v %v %v %v %v %d %s", s.Owner, s.Folder, s.Link, s.Open, s.Protected, s.AutoInherited, s.Attributes, s.ACL))
}

// AccessBytes are the entries of the list of s as Windows stores them, in the order of winacl.Entries, which has to
// accept s.
func AccessBytes(s fsys.Security) (out [][]byte) {
	if s.Open {
		return nil
	}
	rest := s.ACL[accessHeader:]
	for range binary.LittleEndian.Uint16(s.ACL[4:]) { // there may be free room behind them
		n := binary.LittleEndian.Uint16(rest[2:])
		out = append(out, rest[:n])
		rest = rest[n:]
	}
	return out
}

const accessHeader = 8 // of a list: revision, 0, size, count, 0

// AccessEntry reads one of AccessBytes.
func AccessEntry(raw []byte) (winacl.Entry, error) {
	list := []byte{4, 0, 0, 0, 1, 0, 0, 0} // 4 is for entries of every type
	if len(raw) > 1<<16-1-accessHeader {
		return winacl.Entry{}, winacl.ErrDamaged
	}
	binary.LittleEndian.PutUint16(list[2:], uint16(accessHeader+len(raw)))
	all, err := winacl.Entries(fsys.Security{ACL: append(list, raw...)})
	if err != nil {
		return winacl.Entry{}, err
	}
	return all[0], nil
}

// AccountSIDs are the SIDs of users and groups that this machine knows by name or SID, "" for the others.
func AccountSIDs(ctx context.Context, typed []string) ([]string, error) {
	files, err := device()
	if err != nil {
		return nil, err
	}
	found, err := files.Accounts(ctx, typed)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(found))
	for i, a := range found {
		out[i] = a.SID
	}
	return out, nil
}

// SeenEntry is an entry as ReadSecurity has shown it.
type SeenEntry struct{ Path, Revision string }

// SecurityOrder says what to change of Entries, each only while it is as it was seen. A link among them is changed
// itself, and none is followed.
type SecurityOrder struct {
	Entries []SeenEntry
	// Inside takes in everything the folders hold. What takes rights over from them gets the new ones also without it.
	Inside bool
	Change winacl.Change
}

// ChangeSecurity is ChangePermissions for Windows.
func ChangeSecurity(ctx context.Context, way PermissionsWay, o SecurityOrder, report func(TransferState)) (left []Untransferred, err error) {
	revisions := map[string]string{}
	var rels []string
	for _, e := range o.Entries {
		revisions[e.Path] = e.Revision
		rels = append(rels, e.Path)
	}
	return changeEntries(ctx, way, rels, report, func(paths []string, asked map[string]string) entriesChange {
		seen := &seenEntries{FS: way, by: map[string]*seenEntry{}}
		for _, at := range paths {
			seen.by[at] = &seenEntry{revision: revisions[asked[at]]}
		}
		change := fileops.NewSecurityChange(fileops.SecuritySpec{
			Paths: paths, Below: o.Inside, Change: o.Change, Journal: new(fileops.Journal), // nothing takes it back
			Connect: func(context.Context, string) (fsys.FS, error) { return seen, nil },
		})
		return entriesChange{run: change.Run, count: func(ctx context.Context) error {
			_, err := change.Check(ctx)
			return err
		}}
	})
}

// seenEntries refuses what is no longer as it was seen, and lets the kit take a chosen link for an entry of its own
// that holds nothing, since the kit leaves links out.
type seenEntries struct {
	fsys.FS
	mu sync.Mutex
	by map[string]*seenEntry
}

type seenEntry struct {
	revision string
	link     bool
	now      *fsys.Security // what this change has made of it, nil before
}

// Security implements fsys.FS.
func (s *seenEntries) Security(ctx context.Context, name string) (fsys.Security, error) {
	is, err := s.FS.Security(ctx, name)
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.by[name]
	if err != nil || e == nil {
		return is, err
	}
	if e.now == nil && revisionOf(is) != e.revision || e.now != nil && !winacl.Same(is, *e.now) {
		return is, sinceError(fsys.OpSecurity, name)
	}
	e.link, is.Link = is.Link, false
	return is, nil
}

func sinceError(op fsys.Op, name string) error {
	return &fsys.Error{Op: op, Path: name, Kind: fsys.ErrChanged, Err: ErrSince}
}

// SetSecurity implements fsys.FS.
func (s *seenEntries) SetSecurity(ctx context.Context, name string, was, now fsys.Security) error {
	s.mu.Lock()
	e := s.by[name]
	if e != nil {
		was.Link, now.Link = e.link, e.link
	}
	s.mu.Unlock()
	if err := s.FS.SetSecurity(ctx, name, was, now); err != nil || e == nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e.now = &now
	return nil
}

// List implements fsys.FS.
func (s *seenEntries) List(ctx context.Context, name string) (fsys.Listing, error) {
	s.mu.Lock()
	e := s.by[name]
	link := e != nil && e.link
	s.mu.Unlock()
	if link {
		return nothing{}, nil
	}
	return s.FS.List(ctx, name)
}

// nothing is the listing of an empty folder.
type nothing struct{}

func (nothing) Next(context.Context) ([]fsys.Info, error) { return nil, io.EOF }
func (nothing) Close() error                              { return nil }

// entriesChange is a change of the kit. count may fail for what run finds out too.
type entriesChange struct {
	count func(context.Context) error
	run   func(context.Context, *jobs.Progress) error
}
