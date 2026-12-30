//go:build unix

package server

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// stranger is the number of a user that no machine has.
const stranger = "54321"

func (c *testClient) permit(p api.FilesPermissionsSet) string {
	c.t.Helper()
	var out api.FileJobStarted
	c.must(api.MethodFilesPermissionsSet, p, &out)
	return out.Job
}

func wantMode(t *testing.T, name string, want fs.FileMode) {
	t.Helper()
	if info, err := os.Lstat(name); err != nil || info.Mode() != want {
		t.Errorf("%s has %v, want %v, %v", name, info, want, err)
	}
}

func TestFilesPermissions(t *testing.T) {
	dir := t.TempDir()
	one, two := filepath.Join(dir, "d", "one"), filepath.Join(dir, "two")
	put(t, one, "")
	put(t, two, "")
	for name, mode := range map[string]fs.FileMode{one: 0o600, two: 0o755 | fs.ModeSetuid, filepath.Dir(one): 0o755} {
		if err := os.Chmod(name, mode); err != nil {
			t.Fatal(err)
		}
	}
	s := startServer(t, newFake())
	c := s.connect(proto.CapFilesPermissions)
	if !c.conn.Agreed().Has(proto.CapFilesPermissions) {
		t.Error("the server does not say that it can change permissions")
	}
	set := api.FilesPermissionsSet{FilesAt: api.FilesAt{Root: dir}, Paths: []string{"d", "two"}, Inside: true,
		Folders: &api.ModeChange{Clear: 0o005}, Files: &api.ModeChange{Set: 0o040, Clear: 0o004}}
	set.Owner = c.wantPermissions(set.FilesAt)
	job := c.permit(set)
	s.connect().wantCode(api.CodeNotFound, api.MethodFilesJobRead, api.FileJobRef{Job: job})
	if got := c.finished(job); got.Failed || got.LeftCount != 0 || got.NoRights || got.Files != 3 || got.TotalFiles != 3 {
		t.Errorf("%+v", got)
	}
	wantMode(t, filepath.Dir(one), 0o750|fs.ModeDir)
	wantMode(t, one, 0o640)
	wantMode(t, two, 0o751|fs.ModeSetuid)
	set.Paths = []string{"../two", "none"}
	if got := c.finished(c.permit(set)); got.LeftCount != 2 || got.NoRights {
		t.Errorf("%+v", got)
	}
}

// wantPermissions reads those of the folder d and the file two at the root at, and returns their owner.
func (c *testClient) wantPermissions(at api.FilesAt) string {
	t := c.t
	t.Helper()
	var is api.FilesPermissions
	c.must(api.MethodFilesPermissionsRead, api.FilesPermissionsRead{FilesAt: at, Paths: []string{"d", "two", "none"}}, &is)
	if len(is.Entries) != 3 || is.Entries[0].Kind != api.FileKindDir || is.Entries[1].Mode != 0o755|api.ModeSetuid ||
		!is.Entries[1].Own || is.Entries[1].Owner == "" || is.Entries[1].Group == "" || is.Entries[2].Reason != "no such file or folder" {
		t.Errorf("%+v", is)
	}
	return is.Entries[0].Owner
}

func TestFilesPermissionsRefuse(t *testing.T) {
	c := startServer(t, newFake()).connect()
	set := api.FilesPermissionsSet{FilesAt: api.FilesAt{Root: t.TempDir()}, Paths: []string{"a"}}
	var names api.FilesAccounts
	c.must(api.MethodFilesPermissionsAccounts, nil, &names)
	if !slices.Contains(names.Users, "root") || len(names.Groups) == 0 {
		t.Errorf("%+v", names)
	}
	for _, change := range []func(*api.FilesPermissionsSet){
		func(p *api.FilesPermissionsSet) { p.Paths = nil },
		func(p *api.FilesPermissionsSet) { p.Paths = make([]string, api.MaxPermissionPaths+1) },
		func(p *api.FilesPermissionsSet) { p.Files = &api.ModeChange{Set: api.ModeSetuid} },
		func(p *api.FilesPermissionsSet) { p.Folders = &api.ModeChange{Clear: api.ModeSticky} },
		func(p *api.FilesPermissionsSet) { p.Files = &api.ModeChange{Set: 1, Clear: 1} },
		func(p *api.FilesPermissionsSet) { p.Owner = "nobody has this name" },
		func(p *api.FilesPermissionsSet) { p.Group = "nobody has this name" },
	} {
		p := set
		change(&p)
		c.wantCode(api.CodeInvalid, api.MethodFilesPermissionsSet, p)
	}
}

// many puts files into the folder of h that the service takes a while for.
func (h *sudoHost) many(t *testing.T, n int) api.FilesPermissionsSet {
	t.Helper()
	put(t, filepath.Join(h.dir, slowName), "")
	for i := range n {
		put(t, filepath.Join(h.dir, "many", strconv.Itoa(i)), "")
	}
	return api.FilesPermissionsSet{FilesAt: api.FilesAt{Root: h.dir}, Paths: []string{"many"}, Owner: stranger,
		Files: &api.ModeChange{Set: 0o001}, Inside: true, Sudo: true}
}

// changed counts the files of many that the service has reached.
func (h *sudoHost) changed(t *testing.T) (n int) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(h.dir, "many"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if info, err := e.Info(); err == nil && info.Mode()&0o001 != 0 {
			n++
		}
	}
	return n
}

func TestPermissionsWithSudo(t *testing.T) {
	h := newSudoHost(t, 0)
	h.mode(t, h.path(), 0o060|fs.ModeSetuid)
	c, _ := h.attach(80, 24)
	set := api.FilesPermissionsSet{FilesAt: api.FilesAt{Root: h.dir}, Paths: []string{h.file.Path}, Owner: stranger,
		Files: &api.ModeChange{Set: 0o004}}
	if got := c.finished(c.permit(set)); !got.NoRights || got.LeftCount != 1 || got.Left[0].Reason != "no permission" {
		t.Errorf("%+v", got)
	}
	wantMode(t, h.path(), 0o060|fs.ModeSetuid)
	set.Sudo = true
	c.wantCode(api.CodeSudoClosed, api.MethodFilesPermissionsSet, set)
	c.openSudo(api.SudoFiveMinutes)
	if got := c.finished(c.permit(set)); got.NoRights || got.LeftCount != 0 || got.Failed || got.Files != 1 {
		t.Errorf("%+v", got)
	}
	wantMode(t, h.path(), 0o064|fs.ModeSetuid)
	h.mode(t, h.path(), 0o060)
	var read api.FileContent
	if c.must(api.MethodFilesRead, h.read(true), &read); read.Owner != stranger {
		t.Errorf("it belongs to %q", read.Owner)
	}
}

// An open sudo changes nothing for another connection, for a command or without being asked for.
func TestPermissionsWithSudoServeNobodyElse(t *testing.T) {
	h := newSudoHost(t, 0)
	c, _ := h.attach(80, 24)
	c.openSudo(api.SudoConnection)
	other, _ := h.attach(80, 24)
	set := api.FilesPermissionsSet{FilesAt: api.FilesAt{Root: h.dir}, Paths: []string{h.file.Path}, Owner: stranger,
		Files: &api.ModeChange{Set: 0o004}}
	for name, who := range map[string]*testClient{"another client": other, "a command": h.connect(), "the same client": c} {
		set.Sudo = false
		if got := who.finished(who.permit(set)); !got.NoRights || got.LeftCount != 1 {
			t.Errorf("%s: %+v", name, got)
		}
		if set.Sudo = true; who != c {
			who.wantCode(api.CodeSudoClosed, api.MethodFilesPermissionsSet, set)
		}
	}
	wantMode(t, h.path(), 0o060)

	if err := os.Symlink("etc/service.conf", filepath.Join(h.dir, "link")); err != nil {
		t.Fatal(err)
	}
	set.Paths = []string{"link", "../other"}
	if got := c.finished(c.permit(set)); got.LeftCount != 1 {
		t.Errorf("%+v", got)
	}
	wantMode(t, h.path(), 0o060)
}

func TestPermissionsEndWithSudo(t *testing.T) {
	const files = 150
	for name, one := range map[string]struct {
		keep   string
		minute time.Duration
		end    func(c *testClient) // nil waits for the end of the time
		gone   bool
	}{
		"in time":             {keep: api.SudoFiveMinutes, minute: 300 * time.Millisecond},
		"at once":             {keep: api.SudoConnection, end: func(c *testClient) { c.must(api.MethodSudoStop, nil, nil) }},
		"at once, for one":    {keep: api.SudoOnce, end: func(c *testClient) { c.must(api.MethodSudoStop, nil, nil) }},
		"with the connection": {keep: api.SudoConnection, gone: true, end: func(c *testClient) { c.conn.Close() }},
	} {
		t.Run(name, func(t *testing.T) {
			h := newSudoHost(t, one.minute)
			set := h.many(t, files)
			c, _ := h.attach(80, 24)
			c.openSudo(one.keep)
			job := c.permit(set)
			if one.end != nil {
				testutil.WaitFor(t, deadline, "the first files", func() bool { return h.changed(t) > 0 })
				one.end(c)
			}
			if !one.gone {
				if got := c.finished(job); !got.Failed || !strings.HasPrefix(got.Reason, "sudo ended") {
					t.Errorf("%+v", got)
				}
				c.waitClosed()
			}
			h.noProcess(t)
			if n := h.changed(t); n == files {
				t.Error("all of it was done")
			}
		})
	}
}

func TestPermissionsStop(t *testing.T) {
	h := newSudoHost(t, 0)
	set := h.many(t, 150)
	c, _ := h.attach(80, 24)
	c.openSudo(api.SudoConnection)
	job := c.permit(set)
	testutil.WaitFor(t, deadline, "the first files", func() bool { return h.changed(t) > 0 })
	c.must(api.MethodFilesJobEnd, api.FileJobRef{Job: job}, nil)
	if got := c.finished(job); !got.Failed || got.Reason != "Cancelled." {
		t.Errorf("%+v", got)
	}
	if got := c.sudo(api.MethodSudoState, nil); got.Status != api.SudoOpen {
		t.Errorf("stopping the change ended sudo: %+v", got)
	}
	fmt.Fprintln(t.Output(), h.changed(t), "were changed")
}
