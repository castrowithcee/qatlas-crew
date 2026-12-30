package scenario

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// envTrash lets TestTrash use the trash of the machine and mount file systems. Only the workflow of a throwaway runner
// sets it.
const envTrash = "QCREW_TRASH_SCENARIO"

// placeTaken is why an entry stays in the trash. It is not taken from the package files, which needs cgo.
const placeTaken = "its old place is taken"

func trashWanted(getenv func(string) string) (bool, error) {
	return runnerOnly(getenv, envTrash, "it uses the trash of the user and mounts file systems")
}

func TestTrashScenarioGuard(t *testing.T) {
	for _, c := range []struct {
		trash, actions string
		run, refused   bool
	}{
		{}, {actions: "true"}, {trash: "0", actions: "true"},
		{trash: "1", refused: true}, {trash: "1", actions: "false", refused: true},
		{trash: "1", actions: "true", run: true},
	} {
		env := map[string]string{envTrash: c.trash, "GITHUB_ACTIONS": c.actions}
		run, err := trashWanted(func(name string) string { return env[name] })
		if run != c.run || (err != nil) != c.refused {
			t.Errorf("%+v: %v, %v", c, run, err)
		}
	}
}

// Without the switch the scenario is skipped before it looks for the program, also on a runner. The program named here
// does not exist, so going on would fail.
func TestTrashScenarioStaysOffWithoutSwitch(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		name = strings.ToUpper(name)
		return name == envTrash || name == "GITHUB_ACTIONS" || name == "QCREW_BIN"
	})
	env = append(env, "QCREW_BIN="+filepath.Join(t.TempDir(), "none"))
	for _, actions := range []string{"", "true"} {
		cmd := exec.Command(self, "-test.run=^TestTrash$", "-test.v", "-test.count=1")
		cmd.Env = append(slices.Clip(env), "GITHUB_ACTIONS="+actions)
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), "--- SKIP: TestTrash") {
			t.Errorf("GITHUB_ACTIONS=%q: %v\n%s", actions, err, out)
		}
	}
}

// Delete, the list of the trash, Restore, Undo and a discard of Git with the real trash of the system: on Windows the
// Recycle Bin, on Linux the trash in the home folder and on two file systems of their own.
func TestTrash(t *testing.T) {
	run, err := trashWanted(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if !run {
		t.Skip(envTrash + " is not set")
	}
	s := newTrashScenario(t)
	for _, p := range s.places() {
		t.Run(p.name, func(t *testing.T) {
			for _, one := range []struct {
				name string
				run  func(*trashStep)
			}{
				{"restore a file and a folder", (*trashStep).restores},
				{"undo several entries", (*trashStep).undoes},
				{"restore to a taken place", (*trashStep).restoresBeside},
				{"undo to a taken place", (*trashStep).undoesTaken},
				{"discard a change of Git", (*trashStep).discards},
			} {
				t.Run(one.name, func(t *testing.T) {
					s.t = t
					one.run(&trashStep{s, p})
				})
			}
		})
	}
	s.t = t
	s.ends()
}

// trashStep is one case of the scenario at one place.
type trashStep struct {
	*trashScenario
	p trashPlace
}

// at is the path of the entry rel of the place.
func (s *trashStep) at(rel string) string { return filepath.Join(s.p.work, filepath.FromSlash(rel)) }

func (s *trashStep) write(rel, text string) {
	s.t.Helper()
	err := os.MkdirAll(filepath.Dir(s.at(rel)), 0o700)
	if err == nil {
		err = os.WriteFile(s.at(rel), []byte(text), 0o600)
	}
	if err != nil {
		s.t.Fatal(err)
	}
}

// onDisk fails unless the entry at path holds want, nil for none.
func (s *trashStep) onDisk(path string, want map[string]string) {
	s.t.Helper()
	if got := snapshot(s.t, path); !maps.Equal(got, want) || (got == nil) != (want == nil) {
		s.t.Errorf("%s holds %q, want %q", path, got, want)
	}
}

// inTrash fails unless the trash on the disk holds exactly one entry from rel, with want in it, or none for nil.
func (s *trashStep) inTrash(rel string, want map[string]string) {
	s.t.Helper()
	found := s.p.binned(s.t, s.at(rel))
	switch {
	case want == nil && len(found) != 0:
		s.t.Errorf("the trash still holds %s: %q", rel, found)
	case want != nil && len(found) != 1:
		s.t.Fatalf("the trash on the disk holds %d entries from %s: %q", len(found), s.at(rel), found)
	case want != nil:
		s.onDisk(found[0], want)
	}
}

// listed returns the entry of the list of the trash that was at rel, and whether there is one.
func (s *trashStep) listed(rel string) (api.TrashEntryAt, bool) {
	s.t.Helper()
	for offset := 0; ; {
		var list api.Trash
		s.c.must(api.MethodTrashList, api.TrashList{Offset: offset}, &list)
		for _, e := range list.Entries {
			if samePath(e.From, s.at(rel)) {
				return e.TrashEntryAt, true
			}
		}
		if offset = list.Next; offset == 0 {
			return api.TrashEntryAt{}, false
		}
	}
}

// trash deletes the entries rels and checks that they moved from their places into the trash.
func (s *trashStep) trash(rels ...string) (undo string, before []map[string]string) {
	s.t.Helper()
	for _, rel := range rels {
		before = append(before, snapshot(s.t, s.at(rel)))
	}
	var out api.FilesTrashed
	raw := s.c.must(api.MethodFilesTrash, api.FilesTrash{FilesAt: api.FilesAt{Root: s.p.work}, Paths: rels}, &out)
	if len(out.Entries) != len(rels) || out.Undo == "" ||
		slices.ContainsFunc(out.Entries, func(e api.EntryTrashed) bool { return e.Status != api.FileTrashed }) {
		s.t.Fatalf("trash of %q: %s", rels, raw)
	}
	for i, rel := range rels {
		s.onDisk(s.at(rel), nil)
		s.inTrash(rel, before[i])
		if _, ok := s.listed(rel); !ok {
			s.t.Errorf("%s is not in the list of the trash", rel)
		}
	}
	return out.Undo, before
}

func (s *trashStep) restore(rel string) api.TrashOutcome {
	s.t.Helper()
	entry, ok := s.listed(rel)
	if !ok {
		s.t.Fatalf("%s is not in the list of the trash", rel)
	}
	var out api.TrashOutcome
	s.c.must(api.MethodTrashRestore, api.TrashRestore{TrashEntryAt: entry}, &out)
	return out
}

// back checks that rel holds want again and is no longer in the trash.
func (s *trashStep) back(rel string, want map[string]string) {
	s.t.Helper()
	s.onDisk(s.at(rel), want)
	s.inTrash(rel, nil)
	if _, ok := s.listed(rel); ok {
		s.t.Errorf("%s is still in the list of the trash", rel)
	}
}

// undo takes back a change and expects each entry to end with status and reason.
func (s *trashStep) undo(id string, entries int, status, reason string) {
	s.t.Helper()
	var out api.FilesUndone
	raw := s.c.must(api.MethodFilesUndo, api.FilesUndo{Undo: id}, &out)
	if len(out.Entries) != entries || slices.ContainsFunc(out.Entries, func(e api.EntryUndone) bool {
		return e.Status != status || e.Reason != reason
	}) {
		s.t.Errorf("undo: %s, want %d entries %s %q", raw, entries, status, reason)
	}
}

func (s *trashStep) restores() {
	s.write("restore/file.txt", "one file\n")
	s.write("restore/folder/sub/deep.txt", "in a folder\n")
	for _, rel := range []string{"restore/file.txt", "restore/folder"} {
		_, before := s.trash(rel)
		if out := s.restore(rel); out.Status != api.FileRestored || out.Beside != "" {
			s.t.Errorf("restore of %s: %+v", rel, out)
		}
		s.back(rel, before[0])
	}
}

func (s *trashStep) undoes() {
	rels := []string{"several/a.txt", "several/two words \u00fc.txt", "several/folder"}
	s.write(rels[0], "a\n")
	s.write(rels[1], "b\n")
	s.write(rels[2]+"/c.txt", "c\n")
	id, before := s.trash(rels...)
	s.undo(id, len(rels), api.FileUndone, "")
	for i, rel := range rels {
		s.back(rel, before[i])
	}
}

// A file whose place another one has goes beside it, a folder stays in the trash.
func (s *trashStep) restoresBeside() {
	s.write("beside/file.txt", "old\n")
	_, before := s.trash("beside/file.txt")
	s.write("beside/file.txt", "new\n")
	taken := snapshot(s.t, s.at("beside/file.txt"))
	out := s.restore("beside/file.txt")
	if out.Status != api.FileRestored || out.Beside == "" || !samePath(filepath.Dir(out.Beside), s.at("beside")) ||
		samePath(out.Beside, s.at("beside/file.txt")) {
		s.t.Fatalf("restore to a taken place: %+v", out)
	}
	s.onDisk(out.Beside, before[0])
	s.onDisk(s.at("beside/file.txt"), taken)
	s.inTrash("beside/file.txt", nil)

	s.write("beside/folder/old.txt", "old\n")
	_, before = s.trash("beside/folder")
	s.write("beside/folder/new.txt", "new\n")
	taken = snapshot(s.t, s.at("beside/folder"))
	if out := s.restore("beside/folder"); out.Status != api.FileKept || out.Reason != placeTaken {
		s.t.Errorf("restore of a folder to a taken place: %+v", out)
	}
	s.onDisk(s.at("beside/folder"), taken)
	s.inTrash("beside/folder", before[0])
}

func (s *trashStep) undoesTaken() {
	s.write("taken/file.txt", "old\n")
	id, before := s.trash("taken/file.txt")
	s.write("taken/file.txt", "new\n")
	taken := snapshot(s.t, s.at("taken/file.txt"))
	s.undo(id, 1, api.FileKept, placeTaken)
	s.onDisk(s.at("taken/file.txt"), taken)
	s.inTrash("taken/file.txt", before[0])
	if err := os.Remove(s.at("taken/file.txt")); err != nil {
		s.t.Fatal(err)
	}
	s.undo(id, 1, api.FileUndone, "")
	s.back("taken/file.txt", before[0])
}

func (s *trashStep) discards() {
	const file, added = "repo/file.txt", "repo/added.txt"
	s.write(file, "committed\n")
	s.git("repo", "init", "-q", "-b", "main")
	s.git("repo", "config", "core.autocrlf", "false")
	s.git("repo", "add", "file.txt")
	s.git("repo", "-c", "user.name=scenario", "-c", "user.email=scenario@example.com", "commit", "-q", "-m", "one")
	committed := snapshot(s.t, s.at(file))
	at := api.GitAt{Space: s.space(s.at("repo"))}

	s.write(file, "changed\n")
	changed := snapshot(s.t, s.at(file))
	id := s.discard(at, "file.txt")
	s.onDisk(s.at(file), committed)
	s.inTrash(file, changed)
	s.undo(id, 1, api.FileUndone, "")
	s.back(file, changed)

	s.discard(at, "file.txt")
	out := s.restore(file)
	if out.Status != api.FileRestored || out.Beside == "" {
		s.t.Fatalf("restore of a discarded change: %+v", out)
	}
	s.onDisk(out.Beside, changed)
	s.onDisk(s.at(file), committed)
	s.inTrash(file, nil)
	if err := os.Remove(out.Beside); err != nil {
		s.t.Fatal(err)
	}

	s.write(added, "not in git\n")
	before := snapshot(s.t, s.at(added))
	id = s.discard(at, "added.txt")
	s.onDisk(s.at(added), nil)
	s.inTrash(added, before)
	s.undo(id, 1, api.FileUndone, "")
	s.back(added, before)
}

func (s *trashStep) git(dir string, args ...string) {
	s.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = s.at(dir), s.m.env
	if out, err := cmd.CombinedOutput(); err != nil {
		s.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// discard gives up the change of path and returns the name of its undo.
func (s *trashStep) discard(at api.GitAt, path string) string {
	s.t.Helper()
	var status api.GitStatus
	raw := s.c.must(api.MethodGitStatus, api.GitStatusRead{GitAt: at}, &status)
	i := slices.IndexFunc(status.Changes, func(c api.GitChange) bool { return c.Path == path })
	if i < 0 {
		s.t.Fatalf("no change of %s: %s", path, raw)
	}
	var out api.GitDiscarded
	s.c.must(api.MethodGitDiscard, api.GitDiscard{GitAt: at, Path: path, Revision: status.Changes[i].Revision,
		Confirm: true}, &out)
	if out.Undo == "" {
		s.t.Fatalf("the discard of %s has no undo", path)
	}
	return out.Undo
}

// samePath compares paths as the system does.
func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// snapshot is what the entry at path holds, by the paths below it, nil if there is none.
func snapshot(t *testing.T, path string) map[string]string {
	t.Helper()
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	out := map[string]string{}
	err := filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(path, p)
		if err != nil || d.IsDir() {
			out[filepath.ToSlash(rel)+"/"] = ""
			return err
		}
		b, err := os.ReadFile(p)
		out[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
