//go:build unix

package scenario

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// envSudo lets TestSudoFiles create a user and use sudo. Only the workflow of a throwaway runner sets it.
const envSudo = "QCREW_SUDO_SCENARIO"

func sudoWanted(getenv func(string) string) (bool, error) {
	return runnerOnly(getenv, envSudo, "it creates a user and uses sudo")
}

func TestSudoScenarioGuard(t *testing.T) {
	for _, c := range []struct {
		sudo, actions string
		run, refused  bool
	}{
		{}, {actions: "true"}, {sudo: "0", actions: "true"},
		{sudo: "1", refused: true}, {sudo: "1", actions: "false", refused: true},
		{sudo: "1", actions: "true", run: true},
	} {
		env := map[string]string{envSudo: c.sudo, "GITHUB_ACTIONS": c.actions}
		run, err := sudoWanted(func(name string) string { return env[name] })
		if run != c.run || (err != nil) != c.refused {
			t.Errorf("%+v: %v, %v", c, run, err)
		}
	}
}

// Without the switch the scenario changes nothing and never calls sudo, also on a runner. A decoy in place of sudo
// would tell.
func TestSudoScenarioStaysOffWithoutSwitch(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	decoy, called := filepath.Join(dir, "sudo"), filepath.Join(dir, "called")
	if err := os.WriteFile(decoy, []byte("#!/bin/sh\n: >'"+called+"'\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return name == envSudo || name == "GITHUB_ACTIONS" || name == "PATH" || name == "QCREW_BIN"
	})
	env = append(env, "PATH="+dir+":"+os.Getenv("PATH"), "QCREW_BIN="+decoy)
	for _, actions := range []string{"", "true"} {
		cmd := exec.Command(self, "-test.run=^TestSudoFiles$", "-test.v", "-test.count=1")
		cmd.Env = append(slices.Clip(env), "GITHUB_ACTIONS="+actions)
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), "--- SKIP: TestSudoFiles") {
			t.Errorf("GITHUB_ACTIONS=%q: %v\n%s", actions, err, out)
		}
		if _, err := os.Lstat(called); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("GITHUB_ACTIONS=%q: sudo was called (%v)\n%s", actions, err, out)
		}
	}
}

// Every action on files that can use sudo, with the real sudo and a service with the rights of root: the server of the
// finished program runs as a new user who needs a password for sudo, on files that only root may change.
func TestSudoFiles(t *testing.T) {
	run, err := sudoWanted(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if !run {
		t.Skip(envSudo + " is not set")
	}
	h := newRootHost(t)
	c, other := h.connect(), h.connect()
	h.seed()
	refusals(h, c, other)
	for _, a := range rootActions(h) {
		t.Run(a.name, func(t *testing.T) { h.on(t, c, other).does(a) })
	}
	t.Run("trash restore and erase", func(t *testing.T) { h.on(t, c, other).emptiesTrash() })
	t.Run("shared folder", func(t *testing.T) { h.on(t, c, other).asksForShared() })
	h.stops(c, other)
}

// refusals are the counter-proofs: each action, in each state without the right to it, changes nothing.
func refusals(h *rootHost, c, other *rootClient) {
	t := h.t
	t.Helper()
	before := h.tree()
	refused := func(why string, who *rootClient, a rootAction, sudo bool, want string) {
		t.Helper()
		got := who.act(a, sudo)
		if got.code != want {
			t.Errorf("%s, %s: code %q, want %q, answer %s", a.name, why, got.code, want, got.raw)
		}
		h.wantTree(a.name+", "+why, before)
	}
	all := rootActions(h)
	for _, a := range all {
		refused("without sudo", c, a, false, api.CodeNoRights)
		refused("sudo is not open", c, a, true, api.CodeSudoClosed)
	}
	c.failSudo()
	for _, a := range all {
		refused("after a wrong password", c, a, true, api.CodeSudoClosed)
	}
	c.openSudo(api.SudoConnection)
	for _, a := range all {
		refused("open but not asked for", c, a, false, api.CodeNoRights)
		refused("second connection", other, a, true, api.CodeSudoClosed)
	}
	c.must(api.MethodSudoStop, nil, nil)
	for _, a := range all {
		refused("after End sudo", c, a, true, api.CodeSudoClosed)
	}
	if t.Failed() {
		t.FailNow()
	}
}

// does runs one action with sudo on fresh files and checks them on the disk, then takes it back.
func (s *rootStep) does(a rootAction) {
	h, t := s.h, s.h.t
	t.Helper()
	h.seed()
	before := h.tree()
	want := maps.Clone(before)
	if a.want != nil {
		a.want(want)
	}
	s.c.openSudo(api.SudoOnce)
	got := s.c.act(a, true)
	if got.code != "" || (got.Undo != "") != a.undo {
		t.Fatalf("%s with sudo: code %q, answer %s\n%s", a.name, got.code, got.raw, h.difference(want, h.tree()))
	}
	if a.check != nil {
		a.check(t, got)
	}
	h.wantTree(a.name+" answered "+got.raw, want)
	s.c.waitClosed() // it was for one action
	if a.undo {
		s.undoes(a.name, got.Undo, want, before)
	}
}

func (s *rootStep) undoes(name, id string, changed, before map[string]string) {
	h, t := s.h, s.h.t
	t.Helper()
	s.c.wantCode(api.CodeNoRights, api.MethodFilesUndo, api.FilesUndo{Undo: id})
	s.c.wantCode(api.CodeSudoClosed, api.MethodFilesUndo, api.FilesUndo{Undo: id, Sudo: true})
	s.other.openSudo(api.SudoConnection)
	s.other.wantCode(api.CodeNotFound, api.MethodFilesUndo, api.FilesUndo{Undo: id, Sudo: true})
	s.other.must(api.MethodSudoStop, nil, nil)
	h.wantTree(name+", undo without the right to it", changed)
	s.c.openSudo(api.SudoOnce)
	var out api.FilesUndone
	raw := s.c.must(api.MethodFilesUndo, api.FilesUndo{Undo: id, Sudo: true}, &out)
	for _, e := range out.Entries {
		if e.Status != api.FileUndone {
			t.Errorf("%s, undo: %s", name, raw)
		}
	}
	h.wantTree(name+", undo answered "+raw, before)
	s.c.waitClosed()
}

// asksForShared creates a file in a folder of the runner, who is somebody else for the user of the server.
func (s *rootStep) asksForShared() {
	h, t := s.h, s.h.t
	t.Helper()
	h.seed()
	dest := filepath.Join(h.base, "work", "dest")
	h.sudo("chown", strconv.Itoa(os.Getuid()), dest)
	before := h.tree()
	create := api.FilesCreate{FilesAt: h.at("dest/new"), Sudo: true}
	asks := func(method string, params any) (question string) {
		t.Helper()
		raw, err := s.c.call(method, params)
		var e *proto.Error
		var q api.SudoShared
		if !errors.As(err, &e) || e.Code != api.CodeSudoShared || json.Unmarshal(e.Data, &q) != nil {
			t.Fatalf("%s in a folder of somebody else: %v %s", method, err, raw)
		}
		if len(q.Folders) != 1 || q.Folders[0].Path != dest || q.Folders[0].Reason != api.SharedOwner {
			t.Errorf("%s asks for %+v", method, q)
		}
		return q.Question
	}

	s.c.openSudo(api.SudoConnection)
	question := asks(api.MethodFilesCreate, create)
	h.wantTree("not confirmed", before)
	s.c.must(api.MethodSudoConfirm, api.SudoConfirm{Question: question}, nil)
	var made api.FileCreated
	raw := s.c.must(api.MethodFilesCreate, create, &made)
	want := maps.Clone(before)
	want["dest/new"] = entry(0o644, 0, 0, "")
	h.wantTree("confirmed, answered "+raw, want)
	s.c.must(api.MethodSudoStop, nil, nil)

	s.c.openSudo(api.SudoOnce) // which knows nothing of the answer before
	undo := api.FilesUndo{Undo: made.Undo, Sudo: true}
	question = asks(api.MethodFilesUndo, undo)
	h.wantTree("undo not confirmed", want)
	s.c.must(api.MethodSudoConfirm, api.SudoConfirm{Question: question}, nil)
	raw = s.c.must(api.MethodFilesUndo, undo, nil)
	h.wantTree("undo answered "+raw, before)
	s.c.waitClosed()
}

// emptiesTrash puts two files into the trash of root, gets one back and deletes the other for good.
func (s *rootStep) emptiesTrash() {
	h, t := s.h, s.h.t
	t.Helper()
	h.seed()
	before := h.tree()
	var trashed api.FilesTrashed
	// Names of their own, as the trash of root holds what earlier actions have left there.
	name, gone := "data/back-"+rand.Text(), "data/gone-"+rand.Text()
	s.c.openSudo(api.SudoConnection)
	s.c.must(api.MethodFilesRename, api.FilesRename{FilesAt: h.at("data/a"), Name: filepath.Base(name), Sudo: true}, nil)
	s.c.must(api.MethodFilesRename, api.FilesRename{FilesAt: h.at("data/b"), Name: filepath.Base(gone), Sudo: true}, nil)
	raw := s.c.must(api.MethodFilesTrash, api.FilesTrash{FilesAt: h.at(""), Paths: []string{name, gone}, Sudo: true}, &trashed)
	without := maps.Clone(before)
	delete(without, "data/a")
	delete(without, "data/b")
	h.wantTree("trash answered "+raw, without)

	var list, own api.Trash
	s.c.must(api.MethodTrashList, api.TrashList{Sudo: true}, &list)
	back, erase := h.binned(list, name), h.binned(list, gone)
	s.c.must(api.MethodTrashList, api.TrashList{}, &own)
	if slices.ContainsFunc(own.Entries, func(e api.TrashEntry) bool { return e.Root }) {
		t.Errorf("the trash of root is listed without sudo: %+v", own.Entries)
	}
	s.trashRefused(back, erase, without)

	s.c.openSudo(api.SudoConnection)
	var restored api.TrashOutcome
	raw = s.c.must(api.MethodTrashRestore, api.TrashRestore{TrashEntryAt: back, Sudo: true}, &restored)
	want := maps.Clone(without)
	want[name] = before["data/a"]
	if restored.Status != api.FileRestored {
		t.Errorf("restore: %s", raw)
	}
	h.wantTree("restore answered "+raw, want)
	var erased api.TrashErased
	raw = s.c.must(api.MethodTrashErase, api.TrashErase{Entries: []api.TrashEntryAt{erase}, Sudo: true}, &erased)
	if len(erased.Entries) != 1 || erased.Entries[0].Status != api.FileGone {
		t.Errorf("erase: %s", raw)
	}
	s.c.must(api.MethodTrashList, api.TrashList{Sudo: true}, &list)
	if slices.ContainsFunc(list.Entries, func(e api.TrashEntry) bool { return e.ID == erase.ID }) {
		t.Errorf("erase answered %s, but the entry is still in the trash", raw)
	}
	h.wantTree("erase", want)
	s.c.must(api.MethodSudoStop, nil, nil)
}

// trashRefused are the counter-proofs for the trash of root. The entries stay in it.
func (s *rootStep) trashRefused(back, erase api.TrashEntryAt, without map[string]string) {
	h, t := s.h, s.h.t
	t.Helper()
	s.c.must(api.MethodSudoStop, nil, nil)
	var kept api.TrashOutcome
	raw := s.c.must(api.MethodTrashRestore, api.TrashRestore{TrashEntryAt: back}, &kept)
	if kept.Status != api.FileKept || !kept.NoRights {
		t.Errorf("restore without sudo: %s", raw)
	}
	var erased api.TrashErased
	raw = s.c.must(api.MethodTrashErase, api.TrashErase{Entries: []api.TrashEntryAt{erase}}, &erased)
	if len(erased.Entries) != 1 || erased.Entries[0].Status != api.FileKept || !erased.Entries[0].NoRights {
		t.Errorf("erase without sudo: %s", raw)
	}
	closed := func(who *rootClient) {
		who.wantCode(api.CodeSudoClosed, api.MethodTrashList, api.TrashList{Sudo: true})
		who.wantCode(api.CodeSudoClosed, api.MethodTrashRestore, api.TrashRestore{TrashEntryAt: back, Sudo: true})
		who.wantCode(api.CodeSudoClosed, api.MethodTrashErase, api.TrashErase{Entries: []api.TrashEntryAt{erase}, Sudo: true})
	}
	closed(s.c) // after End sudo
	s.c.openSudo(api.SudoConnection)
	closed(s.other)
	s.c.must(api.MethodSudoStop, nil, nil)
	var list api.Trash
	s.c.openSudo(api.SudoOnce)
	s.c.must(api.MethodTrashList, api.TrashList{Sudo: true}, &list)
	for _, id := range []string{back.ID, erase.ID} {
		if !slices.ContainsFunc(list.Entries, func(e api.TrashEntry) bool { return e.ID == id }) {
			t.Errorf("an entry has left the trash without the right to it: %+v", list.Entries)
		}
	}
	h.wantTree("the refused requests about the trash", without)
}

// wantCode expects a request to be refused with the code.
func (c *client) wantCode(code, method string, params any) {
	c.t().Helper()
	raw, err := c.call(method, params)
	var e *proto.Error
	if !errors.As(err, &e) || e.Code != code {
		c.t().Errorf("%s: %v %s, want code %s", method, err, raw, code)
	}
}
