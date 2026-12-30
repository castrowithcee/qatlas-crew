//go:build unix

package files

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/testutil/rootsftp"
)

// What this process may do is done first and stays as it is, and the rest goes on with more rights.
func TestTransferGoesOnWithMoreRights(t *testing.T) {
	ownTrash(t)
	e, base := asRoot(t)
	root := filepath.Join(base, "root")
	put(t, root, "to/x", "x")
	if err := os.Chmod(filepath.Join(root, "d", "a"), 0); err != nil {
		t.Fatal(err)
	}
	tr, out := carry(t, TransferOrder{From: root, To: root, Into: "to", Paths: []string{"e", "d"}})
	if !out.Entries[0].Done || out.Entries[1].Done || len(out.Left) != 1 || out.Left[0].Path != "d/a" || !Denied(out.Left[0].Err) ||
		out.Change == nil || out.Change.Elevated() {
		t.Fatalf("%+v", out)
	}
	was, err := os.Stat(filepath.Join(root, "to", "d", "b"))
	if err != nil {
		t.Fatal(err)
	}
	out, err = tr.Run(t.Context(), e, quiet)
	none(t, err)
	out.all(t)
	if is, err := os.Stat(filepath.Join(root, "to", "d", "b")); err != nil || !os.SameFile(was, is) {
		t.Error("it was copied twice", err)
	}
	if !out.Change.Elevated() {
		t.Error("an undo would not ask for more rights")
	}
	wantRights(t, root, map[string]fs.FileMode{"to/d": 0o555, "to/d/a": 0})
	for _, u := range e.Undo(t.Context(), root, out.Change, false) {
		none(t, u.Err)
	}
	if got := names(t, filepath.Join(root, "to")); len(got) != 1 {
		t.Errorf("left %q", got)
	}
	wantBinned(t, e, 1) // e went into the trash of the user
}

// wantBinned checks how much the trash of root holds.
func wantBinned(t *testing.T, e *Elevated, n int) []Trashed {
	t.Helper()
	all, err := e.ListTrash(t.Context())
	if err != nil || len(all) != n {
		t.Fatalf("%+v, %v", all, err)
	}
	return all
}

func TestTransferMovesWithMoreRights(t *testing.T) {
	ownTrash(t)
	e, base := asRoot(t)
	root := filepath.Join(base, "root")
	put(t, root, "disk/x", "x")
	when := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := errors.Join(os.Chmod(filepath.Join(root, "d", "a"), 0o060|fs.ModeSetuid), os.Chtimes(filepath.Join(root, "d", "b"), when, when)); err != nil {
		t.Fatal(err)
	}
	before := content(t, filepath.Join(root, "e"))
	job, err := NewTransfer(TransferOrder{From: root, To: root, Into: "disk", Paths: []string{"d"}, Move: true})
	none(t, err)
	out, err := job.Run(t.Context(), e, quiet)
	none(t, err)
	out.all(t)
	wantRights(t, root, map[string]fs.FileMode{"disk/d": 0o555, "disk/d/a": 0o060 | fs.ModeSetuid})
	if info, err := os.Stat(filepath.Join(root, "disk", "d", "b")); err != nil || !info.ModTime().Equal(when) {
		t.Errorf("%v, %v", info, err)
	}
	if info, err := e.files.Lstat(t.Context(), filepath.Join(root, "disk", "d", "b")); err != nil || info.UID != 33 || info.GID != 44 {
		t.Errorf("%+v, %v", info, err)
	}
	if _, err := os.Lstat(filepath.Join(root, "d")); !errors.Is(err, fs.ErrNotExist) {
		t.Error("the original is there", err)
	}
	for _, u := range e.Undo(t.Context(), root, out.Change, false) {
		if u.Err != nil || u.To != "d" {
			t.Errorf("%+v", u)
		}
	}
	wantRights(t, root, map[string]fs.FileMode{"d": 0o555, "d/a": 0o060 | fs.ModeSetuid})
	if left := names(t, filepath.Join(root, "disk")); len(left) != 1 || content(t, filepath.Join(root, "e")) != before {
		t.Errorf("left %q", left)
	}
}

// Nothing can be read without more rights, not even where the entries go to.
func TestTransferWhereOnlyRootGets(t *testing.T) {
	e, base := asRoot(t)
	root := filepath.Join(base, "root")
	put(t, root, "e/a", "old")
	for _, dir := range []string{"d", "e"} {
		if err := os.Chmod(filepath.Join(root, dir), 0); err != nil {
			t.Fatal(err)
		}
	}
	o := TransferOrder{From: filepath.Join(root, "d"), To: filepath.Join(root, "e"), Paths: []string{"a", "b"}, Asked: []string{"a"}, Taken: Replace}
	job, err := NewTransfer(o)
	none(t, err)
	if _, err := job.Taken(t.Context(), nil); !Denied(err) {
		t.Errorf("%v", err)
	}
	if taken, err := job.Taken(t.Context(), e); err != nil || len(taken) != 1 || taken[0].Name != "a" {
		t.Errorf("%+v, %v", taken, err)
	}
	if _, err := job.Run(t.Context(), nil, quiet); !Denied(err) {
		t.Errorf("%v", err)
	}
	out, err := job.Run(t.Context(), e, quiet)
	none(t, err)
	out.all(t)
	none(t, os.Chmod(filepath.Join(root, "e"), 0o755))
	wantContent(t, filepath.Join(root, "e"), "a=a", "b=b", "f=f")
}

// The end of the service leaves nothing half done of what this process can see.
func TestTransferEndsWithTheService(t *testing.T) {
	e, base := asRoot(t)
	root := filepath.Join(base, "root")
	put(t, root, rootsftp.Slow, "")
	put(t, base, rootsftp.Slow, "")
	for _, name := range "0123456789" {
		put(t, root, "e/many/"+string(name), "text")
	}
	seal(t, filepath.Join(root, "e"))
	ctx, stop := context.WithCancel(t.Context())
	job, err := NewTransfer(TransferOrder{From: root, To: root, Into: "d", Paths: []string{"e/many"}})
	none(t, err)
	out, err := job.Run(ctx, e, func(s TransferState) {
		if s.Done.Entries > 2 {
			stop()
		}
	})
	if err != nil || out.Entries[0].Done {
		t.Errorf("%+v, %v", out, err)
	}
	if got := content(t, root); strings.Contains(got, ".qcrew-") {
		t.Errorf("left\n%s", got)
	}
	out, err = job.Run(t.Context(), e, quiet)
	none(t, err)
	out.all(t)
}

// No trash takes the copy, so its undo deletes it. A link that comes before any call in the place of a folder in it
// leads nowhere, and what stays has its rights again.
func TestElevatedUndoDeletesForGood(t *testing.T) {
	for n, swapped := 0, true; swapped; n++ {
		e, base := asRoot(t)
		root := filepath.Join(base, "root")
		put(t, base, "out/in/x", "outside")
		put(t, root, "disk/x", "x")
		none(t, os.Chmod(filepath.Join(root, "disk"), 0o777)) // where others may put a trash
		e.Confirm([]string{filepath.Join(root, "disk")})
		job, err := NewTransfer(TransferOrder{From: root, To: root, Into: "disk", Paths: []string{"d"}})
		none(t, err)
		none(t, job.pass(t.Context(), e, true, quiet))
		c := job.result().Change
		for _, u := range e.Undo(t.Context(), root, c, false) {
			if !errors.Is(u.Err, ErrNoTrash) {
				t.Fatalf("%+v", u)
			}
		}
		wantRights(t, root, map[string]fs.FileMode{"disk/d": 0o555})
		locked, step := false, 0
		swapped = n == 0
		setFault(t, func(string) error {
			info, err := os.Lstat(filepath.Join(root, "disk", "d"))
			locked = locked || err == nil && info.Mode().Perm() == 0o700
			if step++; step == n {
				swapped = true
				if os.Rename(filepath.Join(root, "disk", "d"), filepath.Join(root, "disk", "was")) == nil {
					symlink(t, "../../out", filepath.Join(root, "disk", "d"))
				}
			}
			return nil
		})
		out := e.Undo(t.Context(), root, c, true)
		setNoFault()
		if get(t, base, "out/in/x") != "outside" || get(t, base, "out/kept") != "kept" {
			t.Fatalf("a link before call %d led it out", n)
		}
		if n == 0 && (out[0].Err != nil || !locked || !c.Done()) {
			t.Errorf("%+v, locked %v", out, locked)
		}
	}
}
