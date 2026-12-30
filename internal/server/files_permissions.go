package server

import (
	"context"
	"errors"
	"io/fs"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/fileops"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/files/exchange"
)

const (
	// maxAccountNames is how many users and how many groups an answer names.
	maxAccountNames = 5000
	// accountsPatience bounds the question for them, which a directory in the network may answer.
	accountsPatience = 10 * time.Second
)

func init() {
	methods[api.MethodFilesPermissionsRead] = handle((*client).filesPermissionsRead)
	methods[api.MethodFilesPermissionsAccounts] = handle((*client).filesPermissionsAccounts)
	methods[api.MethodFilesPermissionsSet] = handle((*client).filesPermissionsSet)
}

func permissionsHere(paths []string) error {
	switch {
	case runtime.GOOS == "windows":
		return invalid("Windows keeps owner and rights in another way, see files.security.read")
	case len(paths) == 0 || len(paths) > api.MaxPermissionPaths:
		return invalid("between 1 and %d paths", api.MaxPermissionPaths)
	}
	return nil
}

func (c *client) filesPermissionsRead(p api.FilesPermissionsRead) (any, error) {
	if err := permissionsHere(p.Paths); err != nil {
		return nil, err
	}
	return c.inTree(p.FilesAt, func(tree *files.Tree, _ string) (any, error) {
		for _, path := range p.Paths {
			if tree.InArchive(path, false) {
				return nil, files.ErrInArchive
			}
		}
		out := api.FilesPermissions{Entries: make([]api.EntryPermissions, len(p.Paths)), Sudo: sudoMissing() == nil}
		for i, path := range p.Paths {
			is, err := tree.Permissions(path)
			if err != nil {
				out.Entries[i].Reason = exchange.Reason(err)
				continue
			}
			out.Entries[i] = api.EntryPermissions{Kind: string(is.Kind), Mode: unixMode(is.Mode), Owner: is.Owner,
				Group: is.Group, Own: is.Own}
		}
		return out, nil
	})
}

func unixMode(mode fs.FileMode) uint32 {
	out := uint32(mode.Perm())
	for bit, is := range map[fs.FileMode]uint32{
		fs.ModeSetuid: api.ModeSetuid, fs.ModeSetgid: api.ModeSetgid, fs.ModeSticky: api.ModeSticky,
	} {
		if mode&bit != 0 {
			out |= is
		}
	}
	return out
}

func (c *client) filesPermissionsAccounts(none) (any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), accountsPatience)
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		users, groups, err := files.Accounts(ctx)
		if err != nil {
			return nil, invalid("the users and groups cannot be read")
		}
		return api.FilesAccounts{Users: accountNames(users), Groups: accountNames(groups)}, nil
	})
}

func accountNames(all []string) []string {
	out := []string{}
	for _, name := range all[:min(len(all), maxAccountNames)] {
		out = append(out, strings.ToValidUTF8(name, "\uFFFD"))
	}
	return out
}

func permissionsOrder(p api.FilesPermissionsSet) (o files.PermissionsOrder, err error) {
	o = files.PermissionsOrder{Paths: p.Paths, Inside: p.Inside, UID: -1, GID: -1}
	for _, m := range []struct {
		from *api.ModeChange
		to   *fileops.ModeChange
	}{{p.Folders, &o.Folders}, {p.Files, &o.Files}} {
		if m.from == nil {
			continue
		}
		set, clear := m.from.Set, m.from.Clear
		if (set|clear)&^uint32(fs.ModePerm) != 0 || set&clear != 0 {
			return o, invalid("set and clear are different bits of 0777")
		}
		*m.to = fileops.ModeChange{Set: fs.FileMode(set), Clear: fs.FileMode(clear)}
	}
	known := false
	if p.Owner != "" {
		if o.UID, known = files.UserID(p.Owner); !known {
			return o, invalid("there is no user %q on this machine", p.Owner)
		}
	}
	if p.Group != "" {
		if o.GID, known = files.GroupID(p.Group); !known {
			return o, invalid("there is no group %q on this machine", p.Group)
		}
	}
	return o, nil
}

func (c *client) filesPermissionsSet(p api.FilesPermissionsSet) (any, error) {
	if err := permissionsHere(p.Paths); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		root, err := c.fileRoot(p.FilesAt)
		if err != nil {
			return nil, err
		}
		if err := files.Writable(root, nil, p.Paths...); err != nil {
			return nil, err
		}
		order, err := permissionsOrder(p)
		if err != nil {
			return nil, err
		}
		var g *sudoGrant
		if p.Sudo {
			if g, err = c.holdFor(ctx, entries(root, p.Inside, p.Paths...)); err != nil {
				return nil, err
			}
		}
		id, err := c.s.startJob(&fileJob{owner: c, run: func(ctx context.Context, j *fileJob) error {
			if g == nil {
				return j.changePermissions(ctx, root, order, nil)
			}
			defer c.releaseSudo(g)
			return j.changeWithSudo(ctx, root, order, g)
		}})
		if err != nil {
			if g != nil {
				c.releaseSudo(g)
			}
			return nil, err
		}
		return api.FileJobStarted{Job: id}, nil
	})
}

// changeWithSudo ends with g, whatever ends that.
func (j *fileJob) changeWithSudo(ctx context.Context, root string, o files.PermissionsOrder, g *sudoGrant) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	defer context.AfterFunc(g.over, stop)()
	err := j.changePermissions(ctx, root, o, g)
	if err != nil && g.over.Err() != nil || errors.Is(err, files.ErrEnded) {
		return because{errSudoClosed, "sudo ended before everything was done"}
	}
	return err
}

// changePermissions does what the rights of the server are enough for. Only if something is left for want of them, and
// g is given, all of it runs again with that, which changes nothing that is right already.
func (j *fileJob) changePermissions(ctx context.Context, root string, o files.PermissionsOrder, g *sudoGrant) error {
	report := j.copied
	if g != nil {
		report = func(s files.TransferState) {
			if j.copied(s); g.expired(time.Now()) { // also while the machine slept
				g.end()
			}
		}
	}
	var left []files.Untransferred
	err := withAccess(ctx, root, func(access *files.Access) (err error) {
		left, err = files.ChangePermissions(ctx, access, o, report)
		return err
	})
	lacking := lacksRights(err) || err == nil && slices.ContainsFunc(left, func(l files.Untransferred) bool { return lacksRights(l.Err) })
	if lacking && g != nil {
		var way *files.ElevatedAccess
		if way, err = g.files.Access(ctx, root, false); err == nil {
			left, err = files.ChangePermissions(ctx, way, o, report)
		}
	}
	j.leave(left)
	j.mu.Lock()
	defer j.mu.Unlock()
	j.state.NoRights = lacking && g == nil && sudoMissing() == nil
	return err
}

// leave tells what stayed as it was.
func (j *fileJob) leave(left []files.Untransferred) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.state.LeftCount = len(left)
	for _, l := range left[:min(len(left), maxLeftListed)] {
		j.state.Left = append(j.state.Left, fileLeft(l.Path, l.Err))
	}
}

// withAccess gives do the way of the kit into the folder root with the rights of the server.
func withAccess(ctx context.Context, root string, do func(*files.Access) error) error {
	tree, err := files.Open(root)
	if err != nil {
		return err
	}
	defer func() { _ = tree.Close() }()
	access, err := tree.Access(ctx, false)
	if err != nil {
		return err
	}
	return do(access)
}
