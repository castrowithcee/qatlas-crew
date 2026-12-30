package files

import (
	"fmt"
	"path"
	"slices"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// askSecurity is askPermissions for Windows.
func (a *Area) askSecurity(b batch) {
	switch {
	case !a.client.Can(proto.CapFilesSecurity):
		a.host.Outdated("Changing permissions")
		return
	case len(b.entries) > api.MaxPermissionPaths:
		a.tell(b.place, fmt.Sprintf("Select at most %d entries.", api.MaxPermissionPaths))
		return
	case !a.usable(b):
		return
	}
	req := api.FilesPermissionsRead{FilesAt: api.FilesAt{Root: b.root}, Paths: b.paths()}
	direct(a, api.MethodFilesSecurityRead, req, func(res api.FilesSecurity, err error) {
		why := ""
		if err != nil {
			why = reason(err)
		}
		for _, e := range res.Entries {
			if why == "" {
				why = e.Reason
			}
		}
		if why != "" {
			a.tell(b.place, "Could not read the permissions: "+why+".")
			return
		}
		if a.shown {
			a.host.AskSecurity(a.securityForm(b, res))
		}
	})
}

func (a *Area) securityForm(b batch, res api.FilesSecurity) ui.SecurityForm {
	first := res.Entries[0]
	form := ui.SecurityForm{About: path.Base(b.entries[0].name), Owner: first.Owner, On: switchesOf(first), Open: first.Open}
	if len(b.entries) > 1 {
		form.About = fmt.Sprintf("%d entries", len(b.entries))
	}
	form.Access, form.Differ = commonAccess(res)
	for _, e := range res.Entries {
		form.Folders = form.Folders || e.Kind == api.FileKindDir
		form.Differ = form.Differ || e.Open != first.Open
		form.Mixed |= switchesOf(e) ^ form.On
		if e.Owner != first.Owner {
			form.Owner = ""
		}
	}
	form.Open = form.Open && !form.Differ
	c := a.client
	form.Accounts = a.accounts
	form.Send = func(change ui.SecurityChange, done func(string) bool) {
		s := &permitting{area: a, client: c, batch: b, about: form.About, request: func(bool) (string, any) {
			return api.MethodFilesSecuritySet, securityRequest(b, res, change)
		}}
		s.begin(done)
	}
	return form
}

// commonAccess are the entries of the access list that all have, and whether one has more. Those of folders count, as
// only they say what an entry is for.
func commonAccess(res api.FilesSecurity) (common []api.AccessEntry, differ bool) {
	taken, first := map[int]bool{}, true
	for _, folders := range []bool{true, false} {
		for _, e := range res.Entries {
			if (e.Kind == api.FileKindDir) != folders || taken[e.List] {
				continue
			}
			taken[e.List] = true
			list := res.Lists[e.List]
			if first {
				common, first = list, false
				continue
			}
			before, left := len(common), slices.Clone(list)
			common = slices.DeleteFunc(slices.Clone(common), func(a api.AccessEntry) bool {
				at := slices.IndexFunc(left, func(b api.AccessEntry) bool { return sameAccess(a, b, folders) })
				if at >= 0 {
					left = slices.Delete(left, at, at+1)
				}
				return at < 0
			})
			differ = differ || len(left) > 0 || len(common) < before
		}
	}
	return common, differ
}

func sameAccess(a, b api.AccessEntry, scope bool) bool {
	return a.SID == b.SID && a.Deny == b.Deny && a.Rights == b.Rights && a.Inherited == b.Inherited && !a.Fixed && !b.Fixed &&
		(a.Scope == b.Scope || !scope)
}

var switchNames = map[string]uint32{
	api.AttributeReadOnly: ui.SecurityReadOnly, api.AttributeHidden: ui.SecurityHidden, api.AttributeSystem: ui.SecuritySystem,
}

func switchesOf(e api.EntrySecurity) (on uint32) {
	for _, name := range e.Attributes {
		on |= switchNames[name]
	}
	if e.Inherits {
		on |= ui.SecurityInherits
	}
	return on
}

// securityRequest changes the entries only as they are in res.
func securityRequest(b batch, res api.FilesSecurity, c ui.SecurityChange) api.FilesSecuritySet {
	set := api.FilesSecuritySet{FilesAt: api.FilesAt{Root: b.root}, Owner: c.Owner, Remove: c.Remove, Add: c.Add, Inside: c.Inside}
	for i, at := range b.paths() {
		set.Entries = append(set.Entries, api.SecurityEntry{Path: at, Revision: res.Entries[i].Revision})
	}
	for _, name := range []string{api.AttributeReadOnly, api.AttributeHidden, api.AttributeSystem} {
		switch bit := switchNames[name]; {
		case c.On&bit != 0:
			set.Set = append(set.Set, name)
		case c.Off&bit != 0:
			set.Clear = append(set.Clear, name)
		}
	}
	switch {
	case c.On&ui.SecurityInherits != 0:
		set.Inherit = api.InheritOn
	case c.Off&ui.SecurityInherits != 0:
		set.Inherit = api.InheritOff
	}
	return set
}
