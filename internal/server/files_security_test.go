package server

import (
	"errors"
	"reflect"
	"runtime"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/winacl"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const (
	sidAda   = "S-1-5-21-1-2-3-1000"
	sidUsers = "S-1-5-32-545"
)

func sidsHere(typed []string) ([]string, error) {
	var out []string
	for _, name := range typed {
		out = append(out, map[string]string{"ada": sidAda, sidUsers: sidUsers}[name])
	}
	return out, nil
}

func TestSecurityOrder(t *testing.T) {
	list, err := winacl.Change{Add: []winacl.Entry{{SID: sidUsers, Mask: 0x100081}}}.Of(fsys.Security{ACL: []byte{2, 0, 8, 0, 0, 0, 0, 0}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	order, err := securityOrder(api.FilesSecuritySet{
		Entries: []api.SecurityEntry{{Path: "a", Revision: "1"}}, Owner: "ada", Set: []string{api.AttributeHidden}, Clear: []string{api.AttributeReadOnly},
		Remove: files.AccessBytes(list), Inherit: api.InheritOff, Inside: true,
		Add: []api.AccessNew{{Account: sidUsers, Deny: true, Level: api.AccessModify, Scope: api.ScopeEverything | api.ScopeNotHere}},
	}, sidsHere)
	if err != nil {
		t.Fatal(err)
	}
	if len(order.Change.Remove) != 1 || order.Change.Remove[0].SID != sidUsers || order.Change.Remove[0].Mask != 0x100081 {
		t.Errorf("%+v", order.Change.Remove)
	}
	order.Change.Remove = nil
	want := files.SecurityOrder{Entries: []files.SeenEntry{{Path: "a", Revision: "1"}}, Inside: true, Change: winacl.Change{
		Set: fsys.HiddenEntry, Clear: fsys.ReadOnly, Owner: sidAda, Inherit: winacl.OffCopy,
		Add: []winacl.Entry{{SID: sidUsers, Deny: true, Mask: winacl.Modify.Mask(true), Scope: winacl.Everything | winacl.NotHere}},
	}}
	if !reflect.DeepEqual(order, want) {
		t.Errorf("%+v, want %+v", order, want)
	}
}

func TestSecurityOrderRefuses(t *testing.T) {
	for name, p := range map[string]api.FilesSecuritySet{
		"an owner nobody knows": {Owner: "nobody"},
		"an account":            {Add: []api.AccessNew{{Account: "nobody", Level: api.AccessRead}}},
		"no account":            {Add: []api.AccessNew{{Level: api.AccessRead}}},
		"no level":              {Add: []api.AccessNew{{Account: "ada", Level: api.AccessSpecial}}},
		"no such scope":         {Add: []api.AccessNew{{Account: "ada", Level: api.AccessRead, Scope: 16}}},
		"a scope of nothing":    {Add: []api.AccessNew{{Account: "ada", Level: api.AccessRead, Scope: api.ScopeNotHere}}},
		"no such attribute":     {Set: []string{"archive"}},
		"both":                  {Set: []string{api.AttributeHidden}, Clear: []string{api.AttributeHidden}},
		"no entry":              {Remove: [][]byte{{1, 2, 3}}},
		"too many":              {Remove: make([][]byte, api.MaxAccessChanges+1)},
	} {
		if _, err := securityOrder(p, sidsHere); !errors.Is(err, state.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := securityOrder(api.FilesSecuritySet{Owner: "ada"}, func([]string) ([]string, error) { return nil, errors.New("no answer") }); !errors.Is(err, state.ErrInvalid) {
		t.Error(err)
	}
}

func TestSecurityAnswer(t *testing.T) {
	entry := func(s fsys.Security, kind files.Kind, revision string) (out files.EntrySecurity) {
		out.Security, out.Kind, out.Revision = s, kind, revision
		out.Entries, out.Err = winacl.Entries(s)
		return out
	}
	mine, err := winacl.Change{Set: fsys.HiddenEntry, Add: []winacl.Entry{{SID: sidUsers, Mask: 0x100081, Scope: winacl.Files}, {SID: sidAda, Deny: true, Mask: winacl.Full.Mask(true)}}}.
		Of(fsys.Security{Folder: true, Owner: sidAda, ACL: []byte{2, 0, 8, 0, 0, 0, 0, 0}, Protected: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	broken := files.EntrySecurity{}
	broken.Err = files.ErrLink
	out := securityAnswer([]files.EntrySecurity{entry(mine, files.KindDir, "1"), broken, entry(mine, files.KindFile, "2"),
		entry(fsys.Security{Owner: sidUsers, Open: true}, files.KindFile, "3")}, map[string]string{sidAda: "PC\\ada\xff"})
	raw := files.AccessBytes(mine)
	want := api.FilesSecurity{Entries: []api.EntrySecurity{
		{Kind: api.FileKindDir, Revision: "1", Owner: "PC\\ada\uFFFD", Attributes: []string{api.AttributeHidden}},
		{Reason: files.ErrLink.Error()},
		{Kind: api.FileKindFile, Revision: "2", Owner: "PC\\ada\uFFFD", Attributes: []string{api.AttributeHidden}},
		{Kind: api.FileKindFile, Revision: "3", Owner: sidUsers, Open: true, Inherits: true, List: 1},
	}, Lists: [][]api.AccessEntry{{
		{SID: sidAda, Account: "PC\\ada\uFFFD", Deny: true, Level: api.AccessFull, Rights: 0x1f01ff, Raw: raw[0]},
		{SID: sidUsers, Account: sidUsers, Level: api.AccessSpecial, Rights: 0x100081, Scope: api.ScopeFiles, Raw: raw[1]},
	}, {}}}
	if !reflect.DeepEqual(out, want) {
		t.Errorf("%+v, want\n%+v", out, want)
	}
}

func TestFilesSecurityIsForWindows(t *testing.T) {
	c := startServer(t, newFake()).connect()
	read := api.FilesPermissionsRead{FilesAt: api.FilesAt{Root: t.TempDir()}, Paths: []string{"a"}}
	set := api.FilesSecuritySet{FilesAt: read.FilesAt, Entries: []api.SecurityEntry{{Path: "a"}}}
	if runtime.GOOS == "windows" {
		c.wantCode(api.CodeInvalid, api.MethodFilesPermissionsRead, read)
		read.Paths, set.Entries = nil, nil
	}
	c.wantCode(api.CodeInvalid, api.MethodFilesSecurityRead, read)
	c.wantCode(api.CodeInvalid, api.MethodFilesSecuritySet, set)
}
