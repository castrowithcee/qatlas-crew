package files

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/user"
	"path"
	"runtime"
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-kit/fileops"
	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

// ErrSpecialBits says that the system took a setuid, setgid or sticky bit away.
var ErrSpecialBits = errors.New("the system took the setuid, setgid or sticky bit away")

const specialBits = fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky

// Permissions are who an entry belongs to and who may do what with it.
type Permissions struct {
	Kind Kind
	Mode fs.FileMode // the permissions with the setuid, setgid and sticky bits
	// Owner and Group are names, or numbers of one without a name.
	Owner, Group string
	Own          bool // it belongs to the user of this process
}

// Permissions returns those of the entry rel itself, also of a link.
func (t *Tree) Permissions(rel string) (Permissions, error) {
	name, err := t.unlinked(rel)
	if err != nil {
		return Permissions{}, err
	}
	st, err := t.root.Lstat(name)
	if err != nil {
		return Permissions{}, err
	}
	info := infoOf(name, st)
	return Permissions{
		Kind: kindOf(st.Mode()), Mode: st.Mode() & fileops.Rights, Own: info.UID == os.Geteuid(),
		Owner: userName(info.UID), Group: groupName(info.GID),
	}, nil
}

// UserID is the number of the user of this machine that typed names, also by the number itself.
func UserID(typed string) (int, bool) {
	if u, err := user.Lookup(typed); err == nil {
		typed = u.Uid
	}
	return accountID(typed)
}

// GroupID is UserID for a group.
func GroupID(typed string) (int, bool) {
	if g, err := user.LookupGroup(typed); err == nil {
		typed = g.Gid
	}
	return accountID(typed)
}

// accountID leaves out the largest number, which means none to the system.
func accountID(typed string) (int, bool) {
	id, err := strconv.ParseUint(typed, 10, 32)
	return int(id), err == nil && id < 1<<32-1
}

// Accounts are the names of the users and groups of this machine, as far as it tells.
func Accounts(ctx context.Context) (users, groups []string, err error) {
	files, err := device()
	if err != nil {
		return nil, nil, err
	}
	names := func(all []fileops.Account) (out []string) {
		for _, a := range all {
			out = append(out, a.Name)
		}
		return out
	}
	all := fileops.ReadAccounts(ctx, files)
	return names(all.Users), names(all.Groups), ctx.Err()
}

// PermissionsOrder says what to change of the entries Paths. Links are left out, and none is followed.
type PermissionsOrder struct {
	Paths []string
	// Inside takes in everything the folders hold.
	Inside bool
	// Folders and Files change the permissions of each kind.
	Folders, Files fileops.ModeChange
	UID, GID       int // -1 for the present one
}

// PermissionsWay is how a change reaches the entries: an Access or an ElevatedAccess.
type PermissionsWay interface {
	fsys.FS
	Path(rel string) (string, error)
}

// ChangePermissions does what o says and tells report now and then how far it is. An error means that it ended early,
// left is what could not be changed. It never takes a setuid, setgid or sticky bit away that o does not name.
func ChangePermissions(ctx context.Context, way PermissionsWay, o PermissionsOrder, report func(TransferState)) (left []Untransferred, err error) {
	return changeEntries(ctx, way, o.Paths, report, func(paths []string, _ map[string]string) entriesChange {
		change := fileops.NewAttributes(fileops.AttributesSpec{
			Paths: paths, Below: o.Inside, Folders: o.Folders, Files: o.Files, UID: o.UID, GID: o.GID,
			Connect: func(context.Context, string) (fsys.FS, error) { return newBitKeeper(way), nil },
		})
		return entriesChange{run: change.Run, count: func(ctx context.Context) error {
			_, err := change.Count(ctx)
			return err
		}}
	})
}

// changeEntries runs the change that start makes for the paths of rels for the kit. asked has the rel of each.
func changeEntries(ctx context.Context, way PermissionsWay, rels []string, report func(TransferState),
	start func(paths []string, asked map[string]string) entriesChange,
) (left []Untransferred, err error) {
	asked := map[string]string{} // by the path for the kit
	var paths []string
	for _, rel := range rels {
		at, err := way.Path(rel)
		if errors.Is(err, ErrEnded) {
			return nil, err
		}
		if err != nil {
			left = append(left, Untransferred{rel, transferError(err)})
			continue
		}
		asked[at] = rel
		paths = append(paths, at)
	}
	named := func(name string) string {
		for at := name; at != "/" && at != "."; at = path.Dir(at) {
			if rel, ok := asked[at]; ok {
				return rel + name[len(at):]
			}
		}
		return ""
	}
	change := start(paths, asked)
	status := followed(ctx, func(ctx context.Context, p *jobs.Progress) error {
		// What it cannot count, run finds out too.
		if err := change.count(ctx); ctx.Err() != nil {
			return err
		}
		return change.run(ctx, p)
	}, func(s jobs.Status) {
		report(TransferState{Done: TransferCount{Entries: s.Files}, All: TransferCount{Entries: s.TotalFiles}, Now: named(s.Now)})
	})
	for _, f := range status.Failures {
		left = append(left, Untransferred{named(f.Path), transferError(f.Err)})
	}
	switch {
	case ctx.Err() != nil:
		return left, ctx.Err()
	case errors.Is(status.Err, fsys.ErrDisconnected):
		return left, ErrEnded
	}
	return left, status.Err
}

// bitKeeper keeps the setuid, setgid and sticky bits where the system would take them away without a word: with a new
// owner, and with new permissions from somebody who is not in the group of the entry.
type bitKeeper struct {
	fsys.FS
	groups []int // whose setgid bit this user may set, nil for all
}

func newBitKeeper(way fsys.FS) bitKeeper {
	k := bitKeeper{FS: way}
	if _, own := way.(*Access); own && runtime.GOOS == "linux" && os.Geteuid() != 0 {
		k.groups, _ = os.Getgroups()
		k.groups = append(k.groups, os.Getegid())
	}
	return k
}

// Chmod implements fsys.FS.
func (k bitKeeper) Chmod(ctx context.Context, name string, mode fs.FileMode) error {
	if mode&specialBits == 0 {
		return k.FS.Chmod(ctx, name, mode)
	}
	was, err := k.Lstat(ctx, name)
	if err != nil {
		return err
	}
	if mode&fs.ModeSetgid != 0 && k.groups != nil && !slices.Contains(k.groups, was.GID) {
		return &fsys.Error{Op: fsys.OpChmod, Path: name, Kind: fsys.ErrPermission}
	}
	if err := k.FS.Chmod(ctx, name, mode); err != nil {
		return err
	}
	now, err := k.Lstat(ctx, name)
	if err == nil && now.Mode&specialBits != mode&specialBits {
		err = &fsys.Error{Op: fsys.OpChmod, Path: name, Err: ErrSpecialBits}
	}
	return err
}

// Chown implements fsys.FS. The kit gives the bits back too, but not after a stop.
func (k bitKeeper) Chown(ctx context.Context, name string, uid, gid int) error {
	was, err := k.Lstat(ctx, name)
	if err != nil {
		return err
	}
	if was.Mode&specialBits == 0 {
		return k.FS.Chown(ctx, name, uid, gid)
	}
	ctx = context.WithoutCancel(ctx) // from here on both calls belong together
	if err := k.FS.Chown(ctx, name, uid, gid); err != nil {
		return err
	}
	return k.Chmod(ctx, name, was.Mode)
}
