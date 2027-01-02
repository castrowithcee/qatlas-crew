//go:build unix

package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil/rootsftp"
)

// shared gives folders below that of h to another user, for each sudo that is opened later.
func (h *sudoHost) shared(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		if err := rootsftp.Give(h.dir, filepath.Join(h.dir, name), rootsftp.Others, 0); err != nil {
			t.Fatal(err)
		}
	}
}

// wantShared expects the question for the folders and returns its name.
func (c *testClient) wantShared(method string, params any, folders ...string) (question string) {
	c.t.Helper()
	err := c.call(method, params, nil)
	var e *proto.Error
	if !errors.As(err, &e) || e.Code != api.CodeSudoShared {
		c.t.Fatalf("%s: %v", method, err)
	}
	var q api.SudoShared
	if err := json.Unmarshal(e.Data, &q); err != nil {
		c.t.Fatal(err)
	}
	var got []string
	for _, f := range q.Folders {
		if got = append(got, filepath.Base(f.Path)); f.Reason != api.SharedOwner || f.Name == "" {
			c.t.Errorf("%+v", f)
		}
	}
	if !slices.Equal(got, folders) || q.Total != len(folders) || !strings.Contains(e.Message, q.Folders[0].Path) || !strings.Contains(e.Message, "update") {
		c.t.Errorf("%s asks for %q, want %q: %s", method, got, folders, e.Message)
	}
	return q.Question
}

func (c *testClient) confirm(question string) {
	c.t.Helper()
	c.must(api.MethodSudoConfirm, api.SudoConfirm{Question: question}, nil)
}

type sharedAction struct {
	sudoAction
	shared []string // the folders that count
}

// sharedActions are all actions that change something with sudo, each through folders of another user.
func sharedActions() map[string]sharedAction {
	sum := sha256.Sum256([]byte(secretText))
	out := map[string]sharedAction{
		"save": {sudoAction{method: api.MethodFilesWrite, gone: true, params: func(at api.FilesAt, sudo bool) any {
			return api.FilesWrite{FilesAt: below(at, "etc/service.conf"), Text: "new\n", Revision: hex.EncodeToString(sum[:16]), Encoding: "utf-8", EOL: api.EOLLF, Sudo: sudo}
		}}, []string{"etc"}},
		"save a text": {sudoAction{method: api.MethodTextSave, gone: true, params: func(at api.FilesAt, sudo bool) any {
			return api.FilesTextSave{FilesAt: below(at, "etc/service.conf"), Size: 4, Data: []byte("new\n"), Revision: hex.EncodeToString(sum[:16]), Encoding: "utf-8", EOL: api.EOLLF, Sudo: sudo}
		}}, []string{"etc"}},
		"permissions": {sudoAction{method: api.MethodFilesPermissionsSet, gone: true, params: func(at api.FilesAt, sudo bool) any {
			return api.FilesPermissionsSet{FilesAt: at, Paths: []string{"locked/a"}, Files: &api.ModeChange{Set: 0o001}, Sudo: sudo}
		}}, []string{"locked"}},
		"permissions of all inside": {sudoAction{method: api.MethodFilesPermissionsSet, gone: true, params: func(at api.FilesAt, sudo bool) any {
			return api.FilesPermissionsSet{FilesAt: at, Paths: []string{"locked"}, Inside: true, Files: &api.ModeChange{Set: 0o001}, Sudo: sudo}
		}}, []string{"locked", "sub"}},
		"replace": {sudoAction{method: api.MethodFilesMove, params: func(at api.FilesAt, sudo bool) any {
			return api.FilesMove{FilesAt: at, Paths: []string{"etc/service.conf"}, Into: "locked", Replace: true, Sudo: sudo}
		}}, []string{"etc", "locked"}},
	}
	folders := map[string][]string{
		"create": {"locked"}, "create a folder": {"secret"}, "rename": {"locked"}, "rename several": {"locked"},
		"move": {"locked", "to"}, "move from where nobody looks": {"locked", "secret"}, "copy": {"etc", "to"},
		"move with a copy": {"locked", "sub"}, "trash": {"etc", "locked", "secret"}, "remove": {"locked", "sub"},
		"remove several": {"locked", "sub", "secret"},
	}
	for name, a := range sudoActions {
		if !a.reads {
			out[name] = sharedAction{a, folders[name]}
		}
	}
	return out
}

// Nothing goes with sudo through a folder where others may write before the person on this connection has said so, and
// that holds for as long as this sudo.
func TestSudoAsksForSharedFolders(t *testing.T) {
	for name, a := range sharedActions() {
		t.Run(name, func(t *testing.T) {
			h := newActionHost(t, 0)
			put(t, filepath.Join(h.dir, rootsftp.Disk, "x"), "x")
			h.shared(t, "etc", "locked", "locked/sub", "secret", "own/to")
			at, before := api.FilesAt{Root: h.dir}, h.tree(t)
			same := func(why string) {
				t.Helper()
				if after := h.tree(t); after != before {
					t.Fatalf("%s:\n%s\nbecame\n%s", why, before, after)
				}
			}
			c, other := h.attachUndo(), h.attachUndo()
			c.openSudo(api.SudoOnce)
			c.confirm(c.wantShared(a.method, a.params(at, true), a.shared...))
			c.must(api.MethodSudoStop, nil, nil)
			c.openSudo(api.SudoOnce)
			question := c.wantShared(a.method, a.params(at, true), a.shared...) // the answer went with that sudo
			same("without the answer")

			// Nobody else can answer for this connection, nor gains by its answer.
			other.wantCode(api.CodeSudoClosed, api.MethodSudoConfirm, api.SudoConfirm{Question: question})
			other.openSudo(api.SudoConnection)
			other.wantCode(api.CodeNotFound, api.MethodSudoConfirm, api.SudoConfirm{Question: question})
			c.wantCode(api.CodeNotFound, api.MethodSudoConfirm, api.SudoConfirm{Question: "invented"})
			c.confirm(question)
			c.wantCode(api.CodeNotFound, api.MethodSudoConfirm, api.SudoConfirm{Question: question})
			other.wantShared(a.method, a.params(at, true), a.shared...)
			h.connect(proto.CapFilesSudo).wantCode(api.CodeSudoClosed, a.method, a.params(at, true))
			same("after the answer of one connection")

			code, out := c.act(a.sudoAction, at, true)
			if code != "" || out.Failed {
				t.Fatalf("%q, %+v", code, out)
			}
			c.waitClosed()
			if h.tree(t) == before && name != "create a folder" && !strings.HasPrefix(name, "save") {
				t.Error("nothing has changed")
			}
			if out.Undo != "" {
				h.undoesShared(t, c, out.Undo, before)
			}
		})
	}
}

func (h *sudoHost) undoesShared(t *testing.T, c *testClient, id, before string) {
	t.Helper()
	changed, undo := h.tree(t), api.FilesUndo{Undo: id, Sudo: true}
	c.openSudo(api.SudoOnce)
	err := c.call(api.MethodFilesUndo, undo, nil)
	var e *proto.Error
	var q api.SudoShared
	if !errors.As(err, &e) || e.Code != api.CodeSudoShared || json.Unmarshal(e.Data, &q) != nil {
		t.Fatalf("undo: %v", err)
	}
	if h.tree(t) != changed {
		t.Error("undone without the answer")
	}
	c.confirm(q.Question)
	for _, e := range askUndo(c, undo).Entries {
		if e.Status != api.FileUndone {
			t.Errorf("%+v", e)
		}
	}
	if after := h.tree(t); after != before && !strings.Contains(before, "service.conf") {
		t.Errorf("after the undo there is\n%s\nwant\n%s", after, before)
	}
	c.waitClosed()
}

// One answer is enough for all that follows in the folder, and none is wanted where only root and the user write.
func TestSudoAsksOnceForAFolder(t *testing.T) {
	h := newActionHost(t, 0)
	h.shared(t, "locked")
	c, at := h.attachUndo(), api.FilesAt{Root: h.dir}
	c.openSudo(api.SudoConnection)
	c.must(api.MethodFilesCreate, api.FilesCreate{FilesAt: below(at, "secret/new"), Sudo: true}, nil)
	c.confirm(c.wantShared(api.MethodFilesTrash, api.FilesTrash{FilesAt: at, Paths: []string{"locked/a", "locked/b"}, Sudo: true}, "locked"))
	var made api.FileCreated
	c.must(api.MethodFilesCreate, api.FilesCreate{FilesAt: below(at, "locked/new"), Sudo: true}, &made)
	c.must(api.MethodFilesUndo, api.FilesUndo{Undo: made.Undo, Sudo: true}, nil)
	c.must(api.MethodFilesRemove, api.FilesRemove{FilesAt: below(at, "locked/a"), Sudo: true}, nil)
}

// What the user may do without sudo needs no answer, also with an open one.
func TestOwnRightsAskForNoSharedFolder(t *testing.T) {
	h := newActionHost(t, 0)
	h.shared(t, "own")
	c := h.attachUndo()
	c.openSudo(api.SudoConnection)
	c.must(api.MethodFilesCreate, api.FilesCreate{FilesAt: api.FilesAt{Root: h.dir, Path: "own/new"}, Sudo: true}, nil)
	c.must(api.MethodFilesRemove, api.FilesRemove{FilesAt: api.FilesAt{Root: h.dir, Path: "own/new"}}, nil)
}

func TestSudoAsksBeforeAJobGoesOn(t *testing.T) {
	h := newActionHost(t, 0)
	put(t, filepath.Join(h.dir, "own", "d", "shut"), "shut")
	h.mode(t, filepath.Join(h.dir, "own", "d", "shut"), 0)
	h.shared(t, "own/d")
	at, c := api.FilesAt{Root: h.dir}, h.attachUndo()
	job := c.copies(api.FilesCopy{FilesAt: below(at, "own/to"), From: at, Paths: []string{"own/d", "own/mine"}}).Job
	if first := c.finished(job); !first.NoRights {
		t.Fatalf("%+v", first)
	}
	again := api.FileJobAgain{Job: job, Sudo: true}
	c.openSudo(api.SudoOnce)
	question := c.wantShared(api.MethodFilesJobAgain, again, "d")
	if _, err := os.Lstat(filepath.Join(h.dir, "own/to/d/shut")); err == nil {
		t.Error("it went on without the answer")
	}
	c.confirm(question)
	c.must(api.MethodFilesJobAgain, again, nil)
	if rest := c.finished(job); rest.LeftCount != 0 || rest.Failed {
		t.Errorf("%+v", rest)
	}
	c.waitClosed()
}

func TestSudoAsksBeforeTheTrash(t *testing.T) {
	h := newActionHost(t, 0)
	h.shared(t, "locked/sub")
	c := h.attachUndo()
	all := h.fillTrash(t, c)
	entry := func(name string) []api.TrashEntryAt { return []api.TrashEntryAt{all[name], all["mine"]} }
	erase := api.TrashErase{Entries: entry("sub"), Sudo: true}
	question := c.wantShared(api.MethodTrashErase, erase, "sub")
	if left := c.binned(true); len(left) != 4 {
		t.Errorf("deleted without the answer: %+v", left)
	}
	c.confirm(question)
	var erased api.TrashErased
	c.must(api.MethodTrashErase, erase, &erased)
	if want := (api.TrashOutcome{Status: api.FileGone}); !slices.Equal(erased.Entries, []api.TrashOutcome{want, want}) {
		t.Errorf("%+v", erased)
	}
	c.must(api.MethodSudoStop, nil, nil)

	h.shared(t, "locked")
	c.openSudo(api.SudoOnce)
	restore := api.TrashRestore{TrashEntryAt: all["a"], Sudo: true}
	question = c.wantShared(api.MethodTrashRestore, restore, "locked")
	if _, err := os.Lstat(filepath.Join(h.dir, "locked/a")); err == nil {
		t.Error("restored without the answer")
	}
	c.confirm(question)
	var back api.TrashOutcome
	if c.must(api.MethodTrashRestore, restore, &back); back.Status != api.FileRestored {
		t.Errorf("%+v", back)
	}
}

// A method that takes sudo and changes something has a test here.
func TestEveryMethodWithSudoAsksForSharedFolders(t *testing.T) {
	tested := map[string]bool{
		api.MethodFilesUndo: true, api.MethodFilesJobAgain: true, api.MethodTrashErase: true, api.MethodTrashRestore: true,
		// These change nothing.
		api.MethodFilesList: true, api.MethodFilesRead: true, api.MethodTrashList: true, api.MethodTextOpen: true,
	}
	for _, a := range sharedActions() {
		tested[a.method] = true
	}
	for _, m := range api.Methods {
		takes := m.Args != nil && slices.ContainsFunc(api.Fields(reflect.TypeOf(m.Args)), func(f api.Field) bool { return f.Name == "sudo" })
		if takes && !tested[m.Name] {
			t.Errorf("%s has no test", m.Name)
		}
		delete(tested, m.Name)
	}
	if len(tested) > 0 {
		t.Errorf("no methods: %q", slices.Collect(maps.Keys(tested)))
	}
}
