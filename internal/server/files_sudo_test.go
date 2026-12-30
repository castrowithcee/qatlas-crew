//go:build unix

package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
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
	"github.com/castrowithcee/qatlas-crew/internal/testutil/rootsftp"
)

// attachUndo is attach for a client that can take changes back.
func (h *sudoHost) attachUndo() *testClient {
	h.t.Helper()
	c := h.connect(proto.CapFilesUndo, proto.CapFilesSudo)
	c.must(api.MethodClientAttach, api.Size{Cols: 80, Rows: 24}, nil)
	return c
}

// newActionHost has beside etc, where only root may change something, the folder own with files that anybody may change.
func newActionHost(t *testing.T, minute time.Duration) *sudoHost {
	t.Helper()
	ownTrash(t)
	h := newSudoHost(t, minute)
	for name, text := range map[string]string{"own/mine": "mine", "own/to/x": "x", "locked/a": "a", "locked/b": "b", "locked/sub/c": "c", "secret/s": "s"} {
		put(t, filepath.Join(h.dir, filepath.FromSlash(name)), text)
	}
	h.seal(t, "locked", 0o555)
	h.seal(t, "secret", 0)
	return h
}

func (h *sudoHost) seal(t *testing.T, name string, mode fs.FileMode) {
	t.Helper()
	name = filepath.Join(h.dir, name)
	h.mode(t, name, mode)
	t.Cleanup(func() { _ = os.Chmod(name, 0o755) })
}

// tree is every entry of the folder with its permissions, as far as the test can see.
func (h *sudoHost) tree(t *testing.T) string {
	t.Helper()
	var out []string
	_ = filepath.WalkDir(h.dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			t.Error(err)
			return nil
		}
		b, _ := os.ReadFile(p)
		out = append(out, strings.TrimPrefix(p, h.dir)+" "+info.Mode().String()+" "+string(b))
		return nil
	})
	return strings.Join(out, "\n")
}

type sudoAction struct {
	method string
	params func(at api.FilesAt, sudo bool) any
	reads  bool // it changes nothing
	gone   bool // for good
}

func below(at api.FilesAt, name string) api.FilesAt { at.Path = name; return at }

// sudoActions are all actions on files that can use sudo, on what only root may change.
var sudoActions = map[string]sudoAction{
	"list": {method: api.MethodFilesList, reads: true, params: func(at api.FilesAt, sudo bool) any {
		return api.FilesList{FilesAt: below(at, "secret"), Sudo: sudo}
	}},
	"create": {method: api.MethodFilesCreate, params: func(at api.FilesAt, sudo bool) any {
		return api.FilesCreate{FilesAt: below(at, "locked/new"), Sudo: sudo}
	}},
	"create a folder": {method: api.MethodFilesCreate, params: func(at api.FilesAt, sudo bool) any {
		return api.FilesCreate{FilesAt: below(at, "secret/new"), Folder: true, Sudo: sudo}
	}},
	"rename": {method: api.MethodFilesRename, params: func(at api.FilesAt, sudo bool) any {
		return api.FilesRename{FilesAt: below(at, "locked/a"), Name: "z", Sudo: sudo}
	}},
	"rename several": {method: api.MethodFilesRenameMany, params: func(at api.FilesAt, sudo bool) any {
		return api.FilesRenameMany{FilesAt: at, Sudo: sudo, Entries: []api.EntryName{{Path: "locked/a", Name: "b"}, {Path: "locked/b", Name: "a"}}}
	}},
	"move": {method: api.MethodFilesMove, params: func(at api.FilesAt, sudo bool) any {
		return api.FilesMove{FilesAt: at, Paths: []string{"locked/a", "locked/sub"}, Into: "own/to", Sudo: sudo}
	}},
	"move from where nobody looks": {method: api.MethodFilesMove, params: func(at api.FilesAt, sudo bool) any {
		return api.FilesMove{FilesAt: at, Paths: []string{"secret/s"}, Into: "locked", Sudo: sudo}
	}},
	"copy": {method: api.MethodFilesCopy, params: func(at api.FilesAt, sudo bool) any {
		return api.FilesCopy{FilesAt: below(at, "own/to"), From: at, Paths: []string{"etc/service.conf"}, Sudo: sudo}
	}},
	"move with a copy": {method: api.MethodFilesCopy, params: func(at api.FilesAt, sudo bool) any {
		return api.FilesCopy{FilesAt: below(at, "disk"), From: at, Paths: []string{"locked"}, Move: true, Sudo: sudo}
	}},
	"trash": {method: api.MethodFilesTrash, params: func(at api.FilesAt, sudo bool) any {
		return api.FilesTrash{FilesAt: at, Paths: []string{"locked/a", "secret/s", "etc/service.conf"}, Sudo: sudo}
	}},
	"remove": {method: api.MethodFilesRemove, gone: true, params: func(at api.FilesAt, sudo bool) any {
		return api.FilesRemove{FilesAt: below(at, "locked/sub"), All: true, Sudo: sudo}
	}},
	"remove several": {method: api.MethodFilesRemoveMany, gone: true, params: func(at api.FilesAt, sudo bool) any {
		return api.FilesRemoveMany{FilesAt: at, Paths: []string{"locked/sub", "secret/s"}, All: true, Sudo: sudo}
	}},
}

// told is what an answer about files says of rights.
type told struct {
	Job, Undo string
	NoRights  bool `json:"no_rights"`
	Failed    bool
	Reason    string
	Sudo      bool
	Entries   []struct {
		Status, Reason, To string
		NoRights           bool `json:"no_rights"`
	}
}

// act does an action and returns the code of its error, "no_rights" also if the answer says so of all entries.
func (c *testClient) act(a sudoAction, at api.FilesAt, sudo bool) (code string, out told) {
	c.t.Helper()
	var raw json.RawMessage
	err := c.call(a.method, a.params(at, sudo), &raw)
	var e *proto.Error
	if errors.As(err, &e) {
		return e.Code, out
	}
	if err != nil {
		c.t.Fatal(err)
	}
	read := func() {
		out = told{}
		if err := json.Unmarshal(raw, &out); err != nil {
			c.t.Fatal(err)
		}
	}
	if read(); out.Job != "" {
		raw, _ = json.Marshal(c.finished(out.Job))
		if read(); out.NoRights {
			return api.CodeNoRights, out
		}
		if out.Failed {
			return out.Reason, out
		}
	}
	for _, e := range out.Entries {
		switch {
		case e.NoRights:
			code = api.CodeNoRights
		case e.Status == api.FileFailed || e.Status == api.FileKept:
			return e.Reason, out
		}
	}
	return code, out
}

// No action has more rights without a request that asks for them, on the connection where the password was typed, while
// sudo is open. With all of that each works, and only the same can undo it.
func TestSudoActions(t *testing.T) {
	for name, a := range sudoActions {
		t.Run(name, func(t *testing.T) {
			h := newActionHost(t, 0)
			put(t, filepath.Join(h.dir, rootsftp.Disk, "x"), "x")
			at, before := api.FilesAt{Root: h.dir}, h.tree(t)
			c, other, command := h.attachUndo(), h.attachUndo(), h.connect(proto.CapFilesUndo, proto.CapFilesSudo)
			refused := func(why string, who *testClient, want string, sudo bool) {
				t.Helper()
				if code, out := who.act(a, at, sudo); code != want {
					t.Errorf("%s: %q, %+v", why, code, out)
				}
				if after := h.tree(t); after != before {
					t.Fatalf("%s:\n%s\nbecame\n%s", why, before, after)
				}
			}
			refused("without rights", c, api.CodeNoRights, false)
			refused("sudo is not open", c, api.CodeSudoClosed, true)
			c.failSudo()
			refused("after a wrong password", c, api.CodeSudoClosed, true)

			c.openSudo(api.SudoConnection)
			refused("not asked for", c, api.CodeNoRights, false)
			refused("another client", other, api.CodeSudoClosed, true)
			refused("a command", command, api.CodeSudoClosed, true)
			refused("a command that does not ask", command, api.CodeNoRights, false)
			c.must(api.MethodSudoStop, nil, nil)
			refused("after the end", c, api.CodeSudoClosed, true)

			c.openSudo(api.SudoOnce)
			code, out := c.act(a, at, true)
			if code != "" || (out.Undo == "") != (a.reads || a.gone) {
				t.Fatalf("%q, %+v", code, out)
			}
			c.waitClosed()
			if after := h.tree(t); name != "create a folder" && (after == before) != a.reads {
				t.Errorf("there is\n%s", after)
			}
			if out.Undo != "" {
				h.undoes(t, c, other, out.Undo, before)
			}
		})
	}
}

// failSudo types a wrong password until sudo gives up.
func (c *testClient) failSudo() {
	c.t.Helper()
	c.sudo(api.MethodSudoStart, api.SudoStart{Keep: api.SudoConnection})
	wrong := api.SudoAnswer{Password: []byte(wrongPassword)}
	for range 2 {
		c.sudo(api.MethodSudoAnswer, wrong)
	}
	c.wantCode(api.CodeSudoWrong, api.MethodSudoAnswer, wrong)
}

// undoes checks that a change made with sudo goes back with an open sudo alone, and is kept until then.
func (h *sudoHost) undoes(t *testing.T, c, other *testClient, id, before string) {
	t.Helper()
	changed := h.tree(t)
	c.wantCode(api.CodeNoRights, api.MethodFilesUndo, api.FilesUndo{Undo: id})
	c.wantCode(api.CodeSudoClosed, api.MethodFilesUndo, api.FilesUndo{Undo: id, Sudo: true})
	other.openSudo(api.SudoConnection)
	other.wantCode(api.CodeNotFound, api.MethodFilesUndo, api.FilesUndo{Undo: id, Sudo: true})
	if after := h.tree(t); after != changed {
		t.Fatalf("undone without rights:\n%s\nbecame\n%s", changed, after)
	}
	c.openSudo(api.SudoOnce)
	for _, e := range askUndo(c, api.FilesUndo{Undo: id, Sudo: true}).Entries {
		if e.Status != api.FileUndone {
			t.Errorf("%+v", e)
		}
	}
	c.waitClosed()
	if after := h.tree(t); after != before {
		t.Errorf("after the undo there is\n%s\nwant\n%s", after, before)
	}
	c.wantCode(api.CodeNotFound, api.MethodFilesUndo, api.FilesUndo{Undo: id, Sudo: true})
}

func TestSudoActionsAfterItsTime(t *testing.T) {
	h := newActionHost(t, 100*time.Millisecond)
	c, before := h.attachUndo(), h.tree(t)
	var made api.FileCreated
	c.openSudo(api.SudoFifteenMinutes)
	c.must(api.MethodFilesCreate, api.FilesCreate{FilesAt: api.FilesAt{Root: h.dir, Path: "locked/new"}, Sudo: true}, &made)
	c.waitClosed()
	c.wantCode(api.CodeSudoClosed, api.MethodFilesUndo, api.FilesUndo{Undo: made.Undo, Sudo: true})
	for name, a := range sudoActions {
		if code, out := c.act(a, api.FilesAt{Root: h.dir}, true); code != api.CodeSudoClosed {
			t.Errorf("%s: %q, %+v", name, code, out)
		}
	}
	c.wantCode(api.CodeSudoClosed, api.MethodTrashList, api.TrashList{Sudo: true})
	c.openSudo(api.SudoOnce)
	askUndo(c, api.FilesUndo{Undo: made.Undo, Sudo: true})
	if after := h.tree(t); after != before {
		t.Errorf("there is\n%s\nwant\n%s", after, before)
	}
}

// One question is enough for an action with several entries. What was done without sudo stays done, and one undo takes
// all of it back.
func TestSudoGoesOnWithTheRest(t *testing.T) {
	root := func(h *sudoHost) api.FilesAt { return api.FilesAt{Root: h.dir} }
	for name, one := range map[string]struct {
		method string
		first  func(h *sudoHost) any
		rest   func(h *sudoHost, undo string) any
		undone int
	}{
		"move": {api.MethodFilesMove, func(h *sudoHost) any {
			return api.FilesMove{FilesAt: root(h), Paths: []string{"own/mine", "locked/a", "locked/b"}, Into: "own/to"}
		}, func(h *sudoHost, undo string) any {
			return api.FilesMove{FilesAt: root(h), Paths: []string{"locked/a", "locked/b"}, Into: "own/to", Sudo: true, Undo: undo}
		}, 3},
		"trash": {api.MethodFilesTrash, func(h *sudoHost) any {
			return api.FilesTrash{FilesAt: root(h), Paths: []string{"own/mine", "locked/a", "secret/s"}}
		}, func(h *sudoHost, undo string) any {
			return api.FilesTrash{FilesAt: root(h), Paths: []string{"locked/a", "secret/s"}, Sudo: true, Undo: undo}
		}, 3},
		"rename": {api.MethodFilesRenameMany, func(h *sudoHost) any {
			return api.FilesRenameMany{FilesAt: root(h), Entries: []api.EntryName{{Path: "own/mine", Name: "yours"}, {Path: "locked/a", Name: "b"}, {Path: "locked/b", Name: "a"}}}
		}, func(h *sudoHost, undo string) any {
			return api.FilesRenameMany{FilesAt: root(h), Sudo: true, Undo: undo, Entries: []api.EntryName{{Path: "locked/a", Name: "b"}, {Path: "locked/b", Name: "a"}}}
		}, 3},
	} {
		t.Run(name, func(t *testing.T) {
			h := newActionHost(t, 0)
			c, before := h.attachUndo(), h.tree(t)
			var first, rest told
			c.must(one.method, one.first(h), &first)
			if first.Undo == "" || first.Entries[0].NoRights || !first.Entries[1].NoRights || !first.Entries[2].NoRights {
				t.Fatalf("%+v", first)
			}
			c.openSudo(api.SudoOnce)
			c.must(one.method, one.rest(h, first.Undo), &rest)
			if len(rest.Entries) != 2 || rest.Undo != first.Undo {
				t.Fatalf("%+v", rest)
			}
			for _, e := range rest.Entries {
				if e.NoRights || e.Reason != "" {
					t.Errorf("%+v", e)
				}
			}
			c.waitClosed()
			c.wantCode(api.CodeNoRights, api.MethodFilesUndo, api.FilesUndo{Undo: first.Undo})
			c.openSudo(api.SudoOnce)
			if out := askUndo(c, api.FilesUndo{Undo: first.Undo, Sudo: true}); len(out.Entries) != one.undone {
				t.Errorf("%+v", out)
			}
			if after := h.tree(t); after != before {
				t.Errorf("there is\n%s\nwant\n%s", after, before)
			}
		})
	}
}

// An open sudo does in one request what is left without, and an entry that is refused all the same asks for nothing.
func TestSudoWithMixedEntries(t *testing.T) {
	h := newActionHost(t, 0)
	c := h.attachUndo()
	c.openSudo(api.SudoOnce)
	move := api.FilesMove{FilesAt: api.FilesAt{Root: h.dir}, Paths: []string{"own/mine", "locked/a", "none", "../x"}, Into: "own/to", Sudo: true}
	wantEntries(t, askMove(c, move).Entries, "own/mine moved own/to/mine", "locked/a moved own/to/a", "none failed", "../x failed")
	c.openSudo(api.SudoConnection)
	var out api.FilesMoved
	put(t, filepath.Join(h.dir, "own", "other", "mine"), "other")
	again := api.FilesMove{FilesAt: move.FilesAt, Paths: []string{"own/other/mine", "locked/b"}, Into: "own/to", Replace: true, Sudo: true}
	c.must(api.MethodFilesMove, again, &out)
	wantEntries(t, out.Entries, "own/other/mine moved own/to/mine", "locked/b moved own/to/b")
}

// A question belongs to the action: its answer goes on with the same sudo, also with one for one action.
func TestSudoOnceOutlivesAQuestion(t *testing.T) {
	h := newActionHost(t, 0)
	put(t, filepath.Join(h.dir, "own", "to", "a"), "old")
	put(t, filepath.Join(h.dir, "own", "to", "service.conf"), "old")
	at := api.FilesAt{Root: h.dir}
	c := h.attachUndo()
	open := func(want string) {
		t.Helper()
		testutil.WaitFor(t, deadline, "sudo to be "+want, func() bool { return c.sudo(api.MethodSudoState, nil).Status == want })
	}
	c.openSudo(api.SudoOnce)
	move := api.FilesMove{FilesAt: at, Paths: []string{"locked/a"}, Into: "own/to", Sudo: true}
	wantEntries(t, askMove(c, move).Entries, "locked/a exists")
	open(api.SudoOpen)
	move.Replace = true
	wantEntries(t, askMove(c, move).Entries, "locked/a moved own/to/a")
	open(api.SudoClosed)

	c.openSudo(api.SudoOnce)
	var gone api.FileRemoved
	c.must(api.MethodFilesRemove, api.FilesRemove{FilesAt: below(at, "locked/sub"), Sudo: true}, &gone)
	open(api.SudoOpen)
	if gone.Status != api.FileNotEmpty {
		t.Errorf("%+v", gone)
	}
	copied := api.FilesCopy{FilesAt: below(at, "own/to"), From: at, Paths: []string{"etc/service.conf"}, Sudo: true}
	if got := c.copies(copied); len(got.Taken) != 1 {
		t.Errorf("%+v", got)
	}
	open(api.SudoOpen)
	copied.Taken, copied.Names = api.CopyReplace, []string{"service.conf"}
	if got := c.finished(c.copies(copied).Job); got.Failed || got.LeftCount > 0 {
		t.Errorf("%+v", got)
	}
	open(api.SudoClosed)
}

// A folder that comes in parts is one action.
func TestSudoOnceListsAllParts(t *testing.T) {
	h := newActionHost(t, 0)
	const count = 6000
	h.mode(t, filepath.Join(h.dir, "secret"), 0o755)
	for i := range count - 1 {
		put(t, filepath.Join(h.dir, "secret", fmt.Sprintf("%0240d", i)), "")
	}
	h.mode(t, filepath.Join(h.dir, "secret"), 0)
	c, ask := h.attachUndo(), api.FilesList{FilesAt: below(api.FilesAt{Root: h.dir}, "secret"), Sudo: true}
	c.openSudo(api.SudoOnce)
	n, parts := 0, 0
	for part := (api.FileList{Next: 1}); part.Next != 0; parts++ {
		part = api.FileList{}
		c.must(api.MethodFilesList, ask, &part)
		if n += len(part.Entries); !part.Sudo {
			t.Error("sudo is not named")
		}
		ask.Offset = part.Next
	}
	if n != count || parts < 2 {
		t.Errorf("%d entries in %d parts", n, parts)
	}
	c.waitClosed()
}

func TestSudoFollowsNoLink(t *testing.T) {
	h := newActionHost(t, 0)
	out := t.TempDir()
	put(t, filepath.Join(out, "kept"), "kept")
	if err := os.Symlink(out, filepath.Join(h.dir, "way")); err != nil {
		t.Fatal(err)
	}
	at := api.FilesAt{Root: h.dir}
	c := h.attachUndo()
	c.openSudo(api.SudoConnection)
	for name, a := range map[string]sudoAction{
		"list":   {method: api.MethodFilesList, params: func(at api.FilesAt, sudo bool) any { return api.FilesList{FilesAt: below(at, "way"), Sudo: sudo} }},
		"create": {method: api.MethodFilesCreate, params: func(at api.FilesAt, sudo bool) any { return api.FilesCreate{FilesAt: below(at, "way/new"), Sudo: sudo} }},
		"rename": {method: api.MethodFilesRename, params: func(at api.FilesAt, sudo bool) any {
			return api.FilesRename{FilesAt: below(at, "way/kept"), Name: "z", Sudo: sudo}
		}},
		"move": {method: api.MethodFilesMove, params: func(at api.FilesAt, sudo bool) any {
			return api.FilesMove{FilesAt: at, Paths: []string{"way/kept"}, Into: "own", Sudo: sudo}
		}},
		"into it": {method: api.MethodFilesMove, params: func(at api.FilesAt, sudo bool) any {
			return api.FilesMove{FilesAt: at, Paths: []string{"locked/a"}, Into: "way", Sudo: sudo}
		}},
		"trash": {method: api.MethodFilesTrash, params: func(at api.FilesAt, sudo bool) any {
			return api.FilesTrash{FilesAt: at, Paths: []string{"way/kept"}, Sudo: sudo}
		}},
		"remove": {method: api.MethodFilesRemoveMany, params: func(at api.FilesAt, sudo bool) any {
			return api.FilesRemoveMany{FilesAt: at, Paths: []string{"way/kept"}, All: true, Sudo: sudo}
		}},
		"copy": {method: api.MethodFilesCopy, params: func(at api.FilesAt, sudo bool) any {
			return api.FilesCopy{FilesAt: below(at, "way"), From: at, Paths: []string{"locked/a"}, Sudo: sudo}
		}},
	} {
		if code, out := c.act(a, at, true); code == "" || code == api.CodeNoRights {
			t.Errorf("%s: %q, %+v", name, code, out)
		}
	}
	// The link itself goes.
	var removed api.FilesRemoved
	c.must(api.MethodFilesRemoveMany, api.FilesRemoveMany{FilesAt: at, Paths: []string{"way"}, All: true, Sudo: true}, &removed)
	wantRemoved(t, removed.Entries, "way removed")
	if left := entriesOf(t, out); !slices.Equal(left, []string{"kept"}) {
		t.Errorf("outside are %q", left)
	}
}

// slowly puts files where only root may change them into the folder of h, whose service takes a while for each.
func (h *sudoHost) slowly(t *testing.T, n int) (names []string) {
	t.Helper()
	put(t, filepath.Join(h.dir, slowName), "")
	for i := range n {
		names = append(names, "many/"+strconv.Itoa(i))
		put(t, filepath.Join(h.dir, "many", strconv.Itoa(i)), "text")
	}
	h.seal(t, "many", 0o555)
	return names
}

var sudoEnds = map[string]struct {
	keep   string
	minute time.Duration
	end    func(c *testClient) // nil waits for the end of the time
}{
	"in time":             {keep: api.SudoFiveMinutes, minute: 80 * time.Millisecond},
	"at once":             {keep: api.SudoOnce, end: func(c *testClient) { c.must(api.MethodSudoStop, nil, nil) }},
	"with the connection": {keep: api.SudoConnection, end: func(c *testClient) { c.conn.Close() }},
}

// The end of sudo ends a job that uses it, and leaves nothing half done.
func TestSudoEndsACopy(t *testing.T) {
	const n = 60
	for name, one := range sudoEnds {
		for _, move := range []bool{false, true} {
			t.Run(name+" "+strconv.FormatBool(move), func(t *testing.T) {
				ownTrash(t)
				h := newSudoHost(t, one.minute)
				h.slowly(t, n)
				disk := filepath.Join(h.dir, rootsftp.Disk)
				put(t, filepath.Join(disk, "x"), "x")
				h.seal(t, rootsftp.Disk, 0o555)
				c := h.attachUndo()
				c.openSudo(one.keep)
				at := api.FilesAt{Root: h.dir}
				job := c.copies(api.FilesCopy{FilesAt: below(at, rootsftp.Disk), From: at, Paths: []string{"many"}, Move: move, Sudo: true}).Job
				if one.end != nil {
					testutil.WaitFor(t, deadline, "the first files", func() bool { _, err := os.Lstat(filepath.Join(disk, "many")); return err == nil })
					one.end(c)
				}
				if name != "with the connection" {
					if got := c.finished(job); !got.Failed || !got.NoRights || !strings.HasPrefix(got.Reason, "sudo ended") {
						t.Errorf("%+v", got)
					}
					c.waitClosed()
				}
				h.noProcess(t)
				h.mode(t, filepath.Join(disk, "many"), 0o755)
				for _, left := range entriesOf(t, filepath.Join(disk, "many")) {
					if b, err := os.ReadFile(filepath.Join(disk, "many", left)); err != nil || string(b) != "text" && !strings.HasPrefix(left, ".qcrew-") {
						t.Errorf("%s holds %q, %v", left, b, err)
					}
				}
				if left := entriesOf(t, filepath.Join(h.dir, "many")); len(left) != n {
					t.Errorf("%d originals are left", len(left))
				}
			})
		}
	}
}

// What a request has done before sudo ended can be taken back, and the rest goes on with another one.
func TestSudoEndsAnAction(t *testing.T) {
	ownTrash(t)
	h := newSudoHost(t, 0)
	names := h.slowly(t, 40)
	before := h.tree(t)
	c := h.attachUndo()
	c.openSudo(api.SudoOnce)
	answered := make(chan api.FilesTrashed, 1)
	trash := api.FilesTrash{FilesAt: api.FilesAt{Root: h.dir}, Paths: names, Sudo: true}
	go func() {
		var out api.FilesTrashed
		if err := c.call(api.MethodFilesTrash, trash, &out); err != nil {
			t.Error(err)
		}
		answered <- out
	}()
	testutil.WaitFor(t, deadline, "the first entries", func() bool { return len(entriesOf(t, filepath.Join(h.dir, "many"))) < 35 })
	c.must(api.MethodSudoStop, nil, nil)
	first := <-answered
	trash.Paths = nil
	for _, e := range first.Entries {
		if _, err := os.Lstat(filepath.Join(h.dir, e.Path)); (err == nil) != (e.Status == api.FileFailed && e.NoRights && e.Reason == errSudoEnded.text) {
			t.Errorf("%+v, %v", e, err)
		}
		if e.NoRights {
			trash.Paths = append(trash.Paths, e.Path)
		}
	}
	if len(trash.Paths) == 0 || first.Undo == "" {
		t.Fatalf("%+v", first)
	}
	if err := os.Remove(filepath.Join(h.dir, slowName)); err != nil {
		t.Fatal(err)
	}
	c.openSudo(api.SudoConnection)
	trash.Undo = first.Undo
	var rest api.FilesTrashed
	c.must(api.MethodFilesTrash, trash, &rest)
	if left := entriesOf(t, filepath.Join(h.dir, "many")); len(left) > 0 || rest.Undo != first.Undo {
		t.Errorf("%q, %+v", left, rest)
	}
	if out := askUndo(c, api.FilesUndo{Undo: first.Undo, Sudo: true}); len(out.Entries) != len(names) {
		t.Errorf("%+v", out)
	}
	if after := h.tree(t); after+"\n" == before || len(entriesOf(t, filepath.Join(h.dir, "many"))) != len(names) {
		t.Errorf("there is\n%s", after)
	}
}

// A copy that lacks rights ends with that, and goes on with sudo where it was.
func TestSudoForAJobAgain(t *testing.T) {
	h := newActionHost(t, 0)
	put(t, filepath.Join(h.dir, "own", "d", "open"), "open")
	put(t, filepath.Join(h.dir, "own", "d", "shut"), "shut")
	h.mode(t, filepath.Join(h.dir, "own", "d", "shut"), 0)
	at := api.FilesAt{Root: h.dir}
	c := h.attachUndo()
	job := c.copies(api.FilesCopy{FilesAt: below(at, "own/to"), From: at, Paths: []string{"own/d", "own/mine"}}).Job
	first := c.finished(job)
	if !first.NoRights || first.LeftCount != 1 || first.Entries[1].Status != api.FileCopied {
		t.Fatalf("%+v", first)
	}
	was, err := os.Stat(filepath.Join(h.dir, "own", "to", "d", "open"))
	if err != nil {
		t.Fatal(err)
	}
	c.wantCode(api.CodeSudoClosed, api.MethodFilesJobAgain, api.FileJobAgain{Job: job, Sudo: true})
	other := h.attachUndo()
	other.openSudo(api.SudoConnection)
	other.wantCode(api.CodeNotFound, api.MethodFilesJobAgain, api.FileJobAgain{Job: job, Sudo: true})
	c.openSudo(api.SudoOnce)
	c.must(api.MethodFilesJobAgain, api.FileJobAgain{Job: job, Sudo: true}, nil)
	rest := c.finished(job)
	wantCopied(t, rest, api.EntryCopied{Status: api.FileCopied, Name: "d"}, api.EntryCopied{Status: api.FileCopied, Name: "mine"})
	c.waitClosed()
	if is, err := os.Stat(filepath.Join(h.dir, "own", "to", "d", "open")); err != nil || !os.SameFile(was, is) || rest.NoRights {
		t.Errorf("copied twice: %v, %+v", err, rest)
	}
	c.wantCode(api.CodeNoRights, api.MethodFilesUndo, api.FilesUndo{Undo: rest.Undo})
	c.openSudo(api.SudoOnce)
	askUndo(c, api.FilesUndo{Undo: rest.Undo, Sudo: true})
	if left := entriesOf(t, filepath.Join(h.dir, "own", "to")); !slices.Equal(left, []string{"x"}) {
		t.Errorf("left %q", left)
	}
}

func (c *testClient) binned(sudo bool) (of map[string]api.TrashEntryAt) {
	c.t.Helper()
	var all api.Trash
	c.must(api.MethodTrashList, api.TrashList{Sudo: sudo}, &all)
	of = map[string]api.TrashEntryAt{}
	for _, e := range all.Entries {
		of[e.Name] = e.TrashEntryAt
	}
	return of
}

func TestSudoTrash(t *testing.T) {
	h := newActionHost(t, 0)
	c := h.attachUndo()
	all := h.fillTrash(t, c)
	var back api.TrashOutcome
	c.must(api.MethodTrashRestore, api.TrashRestore{TrashEntryAt: all["a"], Sudo: true}, &back)
	wantText(t, h.dir, "locked/a", "a")
	var erased api.TrashErased
	c.must(api.MethodTrashErase, api.TrashErase{Entries: []api.TrashEntryAt{all["b"], all["sub"], all["a"], all["mine"]}, Sudo: true}, &erased)
	want := []api.TrashOutcome{{Status: api.FileGone}, {Status: api.FileGone},
		{Status: api.FileKept, Reason: "it is no longer in the trash as before"}, {Status: api.FileGone}}
	if back != (api.TrashOutcome{Status: api.FileRestored}) || !slices.Equal(erased.Entries, want) {
		t.Errorf("%+v, %+v", back, erased)
	}
	if left := c.binned(true); len(left) != 0 {
		t.Errorf("%+v", left)
	}
}

// fillTrash puts mine into the trash of the user and a, b and sub into that of root. It leaves sudo open for c.
func (h *sudoHost) fillTrash(t *testing.T, c *testClient) map[string]api.TrashEntryAt {
	t.Helper()
	trash := api.FilesTrash{FilesAt: api.FilesAt{Root: h.dir}, Paths: []string{"own/mine", "locked/a", "locked/b", "locked/sub"}, Sudo: true}
	c.openSudo(api.SudoConnection)
	c.must(api.MethodFilesTrash, trash, nil)
	all := c.binned(true)
	if len(all) != 4 || all["mine"].Root || !all["a"].Root || !all["sub"].Root {
		t.Fatalf("%+v", all)
	}
	return all
}

func TestSudoTrashIsForNobodyElse(t *testing.T) {
	h := newActionHost(t, 0)
	c, other := h.attachUndo(), h.attachUndo()
	all := h.fillTrash(t, c)
	for _, who := range []*testClient{c, other} {
		if own := who.binned(false); !maps.Equal(own, map[string]api.TrashEntryAt{"mine": all["mine"]}) {
			t.Errorf("%+v", own)
		}
	}
	other.wantCode(api.CodeSudoClosed, api.MethodTrashList, api.TrashList{Sudo: true})
	other.wantCode(api.CodeSudoClosed, api.MethodTrashRestore, api.TrashRestore{TrashEntryAt: all["a"], Sudo: true})
	other.wantCode(api.CodeSudoClosed, api.MethodTrashErase, api.TrashErase{Entries: []api.TrashEntryAt{all["a"]}, Sudo: true})
	// Without asking for sudo nobody gets there.
	var kept api.TrashOutcome
	c.must(api.MethodTrashRestore, api.TrashRestore{TrashEntryAt: all["a"]}, &kept)
	var erased api.TrashErased
	c.must(api.MethodTrashErase, api.TrashErase{Entries: []api.TrashEntryAt{all["a"], all["mine"]}}, &erased)
	if !kept.NoRights || kept.Status != api.FileKept || erased.Entries[0] != kept || erased.Entries[1].Status != api.FileGone {
		t.Errorf("%+v, %+v", kept, erased)
	}
	asOwn := all["a"]
	asOwn.Root = false
	var none api.TrashOutcome
	c.must(api.MethodTrashRestore, api.TrashRestore{TrashEntryAt: asOwn}, &none)
	if none.Status != api.FileKept || none.NoRights {
		t.Errorf("%+v", none)
	}
	if left := c.binned(true); len(left) != 3 {
		t.Errorf("%+v", left)
	}
}
