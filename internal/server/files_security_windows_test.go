package server

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// anonymous is a group that no folder of a test gives anything to.
const anonymous = "S-1-5-7"

func (c *testClient) security(at api.FilesAt, paths ...string) (out api.FilesSecurity) {
	c.t.Helper()
	c.must(api.MethodFilesSecurityRead, api.FilesPermissionsRead{FilesAt: at, Paths: paths}, &out)
	return out
}

func (c *testClient) secure(p api.FilesSecuritySet) api.FileJob {
	c.t.Helper()
	var out api.FileJobStarted
	c.must(api.MethodFilesSecuritySet, p, &out)
	return c.finished(out.Job)
}

// ofAnonymous are the entries for it in the list of the entry i, such as "read inherited".
func ofAnonymous(is api.FilesSecurity, i int) (out string, raw [][]byte) {
	for _, a := range is.Lists[is.Entries[i].List] {
		if a.SID != anonymous {
			continue
		}
		if out += a.Level; a.Inherited {
			out += " inherited"
		}
		raw = append(raw, a.Raw)
	}
	return out, raw
}

func wantAnonymous(t *testing.T, is api.FilesSecurity, want ...string) {
	t.Helper()
	for i, text := range want {
		if got, _ := ofAnonymous(is, i); got != text {
			t.Errorf("entry %d has %q, want %q", i, got, text)
		}
	}
}

func (j jobOutcome) want(t *testing.T, files, left int) {
	t.Helper()
	if j.Failed || j.NoRights || j.LeftCount != left || files >= 0 && j.Files != files {
		t.Fatalf("%+v", api.FileJob(j))
	}
}

type jobOutcome api.FileJob

func TestFilesSecurity(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "d", "one"), "")
	put(t, filepath.Join(dir, "two"), "")
	c := startServer(t, newFake()).connect(proto.CapFilesSecurity)
	at := api.FilesAt{Root: dir}
	is := c.security(at, "d", "two", "none")
	if is.Entries[0].Kind != api.FileKindDir || is.Entries[1].Owner == "" || is.Entries[2].Reason != "no such file or folder" {
		t.Fatalf("%+v", is)
	}
	set := api.FilesSecuritySet{FilesAt: at, Set: []string{api.AttributeHidden},
		Add:     []api.AccessNew{{Account: anonymous, Level: api.AccessRead, Scope: api.ScopeEverything}},
		Entries: []api.SecurityEntry{{Path: "d", Revision: is.Entries[0].Revision}, {Path: "two", Revision: is.Entries[1].Revision}}}
	jobOutcome(c.secure(set)).want(t, 3, 0)
	now := c.security(at, "d", "two", "d/one")
	wantAnonymous(t, now, "read", "read", "read inherited")
	if !slices.Equal(now.Entries[1].Attributes, []string{api.AttributeHidden}) || len(now.Entries[2].Attributes) != 0 {
		t.Errorf("%+v", now.Entries)
	}

	// What was read before does not count any more.
	set.Set, set.Add, set.Clear = nil, nil, []string{api.AttributeHidden}
	late := c.secure(set)
	jobOutcome(late).want(t, -1, 2)
	if late.Left[0].Reason != "it has changed since" {
		t.Errorf("%+v", late.Left)
	}
	_, raw := ofAnonymous(now, 1)
	set.Entries, set.Remove = []api.SecurityEntry{{Path: "two", Revision: now.Entries[1].Revision}}, raw
	jobOutcome(c.secure(set)).want(t, 1, 0)
	if now = c.security(at, "two"); len(now.Entries[0].Attributes) != 0 {
		t.Errorf("%+v", now.Entries)
	}
	wantAnonymous(t, now, "")
	set.Owner = "nobody has this name"
	c.wantCode(api.CodeInvalid, api.MethodFilesSecuritySet, set)
}
