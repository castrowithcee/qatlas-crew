package server

import (
	"context"
	"encoding/json"
	"maps"
	"runtime"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/winacl"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/files/exchange"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

func init() {
	methods[api.MethodFilesSecurityRead] = handle((*client).filesSecurityRead)
	methods[api.MethodFilesSecuritySet] = handle((*client).filesSecuritySet)
}

func securityHere(entries int) error {
	switch {
	case runtime.GOOS != "windows":
		return invalid("only Windows keeps access lists, see files.permissions.read")
	case entries == 0 || entries > api.MaxPermissionPaths:
		return invalid("between 1 and %d entries", api.MaxPermissionPaths)
	}
	return nil
}

var attributeNames = map[string]fsys.Attributes{
	api.AttributeReadOnly: fsys.ReadOnly, api.AttributeHidden: fsys.HiddenEntry, api.AttributeSystem: fsys.SystemEntry,
}

var levelNames = map[winacl.Level]string{
	winacl.Read: api.AccessRead, winacl.Modify: api.AccessModify, winacl.Full: api.AccessFull, winacl.Special: api.AccessSpecial,
}

func (c *client) filesSecurityRead(p api.FilesPermissionsRead) (any, error) {
	if err := securityHere(len(p.Paths)); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), accountsPatience)
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		root, err := c.fileRoot(p.FilesAt)
		if err != nil {
			return nil, err
		}
		if err := files.Writable(root, nil, p.Paths...); err != nil {
			return nil, err
		}
		var out api.FilesSecurity
		err = withAccess(ctx, root, func(access *files.Access) error {
			all, names, err := files.ReadSecurity(ctx, access, p.Paths)
			out = securityAnswer(all, names)
			return err
		})
		if err != nil {
			return nil, fileError(err)
		}
		if b, _ := json.Marshal(out); len(b) > proto.MaxFrame/2 {
			return nil, invalid("the access lists are too long to show together, choose fewer entries")
		}
		return out, nil
	})
}

func securityAnswer(all []files.EntrySecurity, names map[string]string) api.FilesSecurity {
	named := func(sid string) string {
		if name := names[sid]; name != "" {
			return strings.ToValidUTF8(name, "\uFFFD")
		}
		return sid
	}
	out := api.FilesSecurity{Entries: make([]api.EntrySecurity, len(all)), Lists: [][]api.AccessEntry{}}
	places := map[string]int{}
	for i, e := range all {
		if e.Err != nil {
			out.Entries[i].Reason = exchange.Reason(e.Err)
			continue
		}
		s := e.Security
		place, known := places[string(s.ACL)]
		if !known {
			place = len(out.Lists)
			places[string(s.ACL)] = place
			out.Lists = append(out.Lists, accessList(e, named))
		}
		is := api.EntrySecurity{Kind: string(e.Kind), Revision: e.Revision, Owner: named(s.Owner), List: place, Open: s.Open, Inherits: !s.Protected}
		for _, name := range slices.Sorted(maps.Keys(attributeNames)) {
			if s.Attributes&attributeNames[name] != 0 {
				is.Attributes = append(is.Attributes, name)
			}
		}
		out.Entries[i] = is
	}
	return out
}

func accessList(e files.EntrySecurity, named func(sid string) string) []api.AccessEntry {
	out := []api.AccessEntry{}
	raw := files.AccessBytes(e.Security)
	for i, a := range e.Entries {
		is := api.AccessEntry{SID: a.SID, Account: named(a.SID), Deny: a.Deny, Level: levelNames[a.Level()], Rights: a.Mask,
			Scope: uint32(a.Scope), Inherited: a.Inherited, Fixed: a.Other}
		if !a.Inherited {
			is.Raw = raw[i]
		}
		out = append(out, is)
	}
	return out
}

func (c *client) filesSecuritySet(p api.FilesSecuritySet) (any, error) {
	if err := securityHere(len(p.Entries)); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), accountsPatience)
	return c.fileLater(ctx, cancel, func(ctx context.Context) (any, error) {
		root, err := c.fileRoot(p.FilesAt)
		if err != nil {
			return nil, err
		}
		paths := make([]string, len(p.Entries))
		for i, e := range p.Entries {
			paths[i] = e.Path
		}
		if err := files.Writable(root, nil, paths...); err != nil {
			return nil, err
		}
		order, err := securityOrder(p, func(typed []string) ([]string, error) { return files.AccountSIDs(ctx, typed) })
		if err != nil {
			return nil, err
		}
		id, err := c.s.startJob(&fileJob{owner: c, run: func(ctx context.Context, j *fileJob) error {
			return j.changeSecurity(ctx, root, order)
		}})
		if err != nil {
			return nil, err
		}
		return api.FileJobStarted{Job: id}, nil
	})
}

// securityOrder reads a request. sids finds the accounts it names.
func securityOrder(p api.FilesSecuritySet, sids func(typed []string) ([]string, error)) (o files.SecurityOrder, err error) {
	o.Inside = p.Inside
	for _, e := range p.Entries {
		o.Entries = append(o.Entries, files.SeenEntry{Path: e.Path, Revision: e.Revision})
	}
	change := &o.Change
	change.Inherit = map[string]winacl.Inherit{api.InheritOn: winacl.On, api.InheritOff: winacl.OffCopy}[p.Inherit]
	if change.Set, err = attributesOf(p.Set); err != nil {
		return o, err
	}
	if change.Clear, err = attributesOf(p.Clear); err != nil {
		return o, err
	}
	if change.Set&change.Clear != 0 {
		return o, invalid("set and clear are different attributes")
	}
	if len(p.Add) > api.MaxAccessChanges || len(p.Remove) > api.MaxAccessChanges {
		return o, invalid("at most %d entries of the access list at once", api.MaxAccessChanges)
	}
	for _, raw := range p.Remove {
		e, err := files.AccessEntry(raw)
		if err != nil {
			return o, invalid("not an entry of an access list")
		}
		change.Remove = append(change.Remove, e)
	}
	err = addAccess(p, sids, change)
	return o, err
}

func attributesOf(names []string) (out fsys.Attributes, err error) {
	for _, name := range names {
		a, known := attributeNames[name]
		if !known {
			return 0, invalid("there is no such attribute")
		}
		out |= a
	}
	return out, nil
}

// addAccess takes the owner and the new entries of p over into change.
func addAccess(p api.FilesSecuritySet, sids func([]string) ([]string, error), change *winacl.Change) error {
	typed := []string{p.Owner}
	for _, a := range p.Add {
		typed = append(typed, a.Account)
	}
	if p.Owner == "" && len(p.Add) == 0 {
		return nil
	}
	found, err := sids(typed)
	if err != nil {
		return invalid("the users and groups cannot be read")
	}
	for i, sid := range found {
		if sid == "" && (i > 0 || p.Owner != "") {
			return invalid("there is no user or group %q on this machine", clip(strings.ToValidUTF8(typed[i], "\uFFFD"), maxGitLine))
		}
	}
	change.Owner = found[0]
	for i, a := range p.Add {
		e, err := newAccess(a, found[i+1])
		if err != nil {
			return err
		}
		change.Add = append(change.Add, e)
	}
	return nil
}

func newAccess(a api.AccessNew, sid string) (winacl.Entry, error) {
	level := winacl.Special
	for l, name := range levelNames {
		if name == a.Level {
			level = l
		}
	}
	nothing := a.Scope != 0 && a.Scope&api.ScopeEverything == 0
	if level == winacl.Special || a.Scope > 0xf || nothing {
		return winacl.Entry{}, invalid("an entry of the access list has a level and a scope that is about something")
	}
	return winacl.Entry{SID: sid, Deny: a.Deny, Mask: level.Mask(a.Deny), Scope: winacl.Scope(a.Scope)}, nil
}

func (j *fileJob) changeSecurity(ctx context.Context, root string, o files.SecurityOrder) error {
	var left []files.Untransferred
	err := withAccess(ctx, root, func(access *files.Access) (err error) {
		left, err = files.ChangeSecurity(ctx, access, o, j.copied)
		return err
	})
	j.leave(left)
	return err
}
