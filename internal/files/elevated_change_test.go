//go:build unix

package files

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/testutil/rootsftp"
)

// asRoot is a service that stands in for one of root, and the folder it serves. That holds the folder root, whose folder
// d this process may only read, and beside it the folder out with the file kept.
func asRoot(t *testing.T) (e *Elevated, base string) {
	t.Helper()
	real, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	base = filepath.Join(real, "base")
	t.Cleanup(func() { // for the end of the temporary folder
		_ = filepath.WalkDir(real, func(p string, d fs.DirEntry, _ error) error {
			if d != nil && d.IsDir() {
				_ = os.Chmod(p, 0o755)
			}
			return nil
		})
	})
	put(t, base, "out/kept", "kept")
	put(t, base, "root/d/a", "a")
	put(t, base, "root/d/b", "b")
	put(t, base, "root/d/in/x", "x")
	put(t, base, "root/e/f", "f")
	symlink(t, "../out", filepath.Join(base, "root", "way"))
	symlink(t, "d", filepath.Join(base, "root", "same"))
	seal(t, filepath.Join(base, "root", "d"))
	symlink(t, ".", filepath.Join(real, "link")) // macOS has its temporary folders below one
	return serve(t, base), base
}

// serve is another service of asRoot for the folder base.
func serve(t *testing.T, base string) *Elevated {
	t.Helper()
	here, there := net.Pipe()
	ended := make(chan error, 1)
	go func() { ended <- rootsftp.Serve(there, filepath.Join(filepath.Dir(base), "link", "base")) }()
	e, err := NewElevated(here)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		here.Close()
		if err := <-ended; err != nil {
			t.Error(err)
		}
	})
	return e
}

// seal keeps this process from changing what the folder dir holds until the test ends.
func seal(t *testing.T, dir string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root has all rights already")
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
}

func folderOf(t *testing.T, e *Elevated, base string) *ElevatedFolder {
	t.Helper()
	f, err := e.Folder(t.Context(), filepath.Join(filepath.Dir(base), "link", "base", "root"))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func errorsOf(all []Outcome) (out []error) {
	for _, o := range all {
		out = append(out, o.Err)
	}
	return out
}

func none(t *testing.T, errs ...error) {
	t.Helper()
	for _, err := range errs {
		if err != nil {
			t.Errorf("%v", err)
		}
	}
}

func each(t *testing.T, want error, errs ...error) {
	t.Helper()
	for i, err := range errs {
		if !errors.Is(err, want) {
			t.Errorf("%d: got %v, want %v", i, err, want)
		}
	}
}

type elevatedChange struct {
	own  func(tr *Tree) error
	more func(f *ElevatedFolder) error
	want string // what is there then, beside the rest
}

func elevatedChanges(ctx context.Context) map[string]elevatedChange {
	return map[string]elevatedChange{
		"create": {
			own:  func(tr *Tree) error { _, err := tr.Create("d/new", false); return err },
			more: func(f *ElevatedFolder) error { _, err := f.Create(ctx, "same/new", false); return err },
			want: "d/new=",
		},
		"create a folder": {
			own:  func(tr *Tree) error { _, err := tr.Create("d/new", true); return err },
			more: func(f *ElevatedFolder) error { _, err := f.Create(ctx, "d/new", true); return err },
			want: "d/new",
		},
		"rename": {
			own:  func(tr *Tree) error { _, err := tr.Rename("d/a", "z"); return err },
			more: func(f *ElevatedFolder) error { _, err := f.Rename(ctx, "d/a", "z"); return err },
			want: "d/z=a",
		},
		"rename several": {
			own: func(tr *Tree) error {
				out, err := tr.RenameMany(ctx, []NewName{{"d/a", "b"}, {"d/b", "a"}})
				return cmpErr(err, out)
			},
			more: func(f *ElevatedFolder) error {
				out, err := f.RenameMany(ctx, []NewName{{"d/a", "b"}, {"d/b", "a"}})
				return cmpErr(err, out)
			},
			want: "d/a=b",
		},
		"move out": {
			own: func(tr *Tree) error {
				out, err := tr.Move([]string{"d/a"}, "e", false)
				return errors.Join(err, out[0].Err)
			},
			more: func(f *ElevatedFolder) error { return f.moves(ctx, "e", "d/a", "d/in", "d/in/x") },
			want: "e/in/x=x",
		},
		"move in": {
			own: func(tr *Tree) error {
				out, err := tr.Move([]string{"e/f"}, "d", false)
				return errors.Join(err, out[0].Err)
			},
			more: func(f *ElevatedFolder) error { return f.moves(ctx, "same", "e/f") },
			want: "d/f=f",
		},
		"trash": {
			own: func(tr *Tree) error { return bin(tr, "d/a")[0] },
			more: func(f *ElevatedFolder) error {
				return errors.Join(errorsOf(f.Trash(ctx, []string{"d/a", "d/in", "d/in/x"}))...)
			},
			want: "d/b=b",
		},
	}
}

// Every change fails with ErrDenied without more rights, works with them, and goes back with them alone.
func TestElevatedChangesAndUndo(t *testing.T) {
	ctx := context.Background()
	for name, one := range elevatedChanges(ctx) {
		t.Run(name, func(t *testing.T) {
			ownTrash(t)
			e, base := asRoot(t)
			root := filepath.Join(base, "root")
			before := content(t, base)
			tr := open(t, root)
			if err := one.own(tr); !Denied(err) {
				t.Errorf("without rights: %v", err)
			}
			if after := content(t, base); after != before {
				t.Errorf("without rights\n%s\nbecame\n%s", before, after)
			}
			f := folderOf(t, e, base)
			if err := one.more(f); err != nil {
				t.Fatal(err)
			}
			if after := content(t, root); after == content(t, base) || !slices.Contains(strings.Split(after, "\n"), one.want) {
				t.Errorf("there is no %s in\n%s", one.want, after)
			}
			c := f.Change()
			if c == nil || !c.Elevated() {
				t.Fatalf("%+v", c)
			}
			for _, u := range tr.Undo(ctx, c, false) {
				if !errors.Is(u.Err, ErrDenied) {
					t.Errorf("undone without rights: %+v", u)
				}
			}
			for _, u := range e.Undo(ctx, root, c, false) {
				if u.Err != nil {
					t.Errorf("%+v", u)
				}
			}
			if after := content(t, base); after != before || !c.Done() {
				t.Errorf("after the undo\n%s\nwant\n%s", after, before)
			}
			wantRights(t, root, map[string]fs.FileMode{"d": 0o555})
		})
	}
}

func cmpErr(err error, out []Named) error {
	for _, n := range out {
		if err == nil {
			err = n.Err
		}
	}
	return err
}

func (f *ElevatedFolder) moves(ctx context.Context, into string, paths ...string) error {
	out, err := f.Move(ctx, paths, into, false, nil)
	return errors.Join(append(errorsOf(out), err)...)
}

func TestElevatedMoveKeepsTheRules(t *testing.T) {
	e, base := asRoot(t)
	root := filepath.Join(base, "root")
	put(t, root, "e/a/old", "old")
	put(t, root, "disk/x", "x")
	f, ctx := folderOf(t, e, base), t.Context()
	move := func(into string, replace bool, paths ...string) []error {
		t.Helper()
		out, err := f.Move(ctx, paths, into, replace, f.Change())
		none(t, err)
		return errorsOf(out)
	}
	each(t, ErrExists, move("e", false, "d/a")...)
	each(t, ErrInside, move("d/in", true, "d")...)
	put(t, root, "e/a/in/a/deep", "deep")
	each(t, ErrHolds, move("e", true, "e/a/in/a")...)
	each(t, ErrRoot, move("e", true, "")...)
	each(t, ErrApart, move("disk", true, "d/a")...)
	none(t, move("e", true, "d/a")...)
	if get(t, root, "e/a") != "a" {
		t.Error("the folder is not replaced")
	}
	put(t, root, "g/a", "other")
	each(t, ErrTwice, move("e", true, "g/a")...)
	none(t, move("d", false, "d/b")...) // it is there
	if left := names(t, filepath.Join(root, "e")); !slices.Equal(left, []string{"a", "f"}) {
		t.Errorf("left %q", left)
	}
	if out := e.Undo(ctx, root, f.Change(), false); len(out) != 1 || !out[0].Replaced || out[0].Err != nil {
		t.Errorf("%+v", out)
	}
	if out, _ := f.Move(ctx, []string{"d/a"}, "none", false, nil); out != nil {
		t.Error("moved to nowhere")
	}
}

func TestElevatedRemove(t *testing.T) {
	e, base := asRoot(t)
	root := filepath.Join(base, "root")
	symlink(t, "../../../out", filepath.Join(root, "e", "away"))
	seal(t, filepath.Join(root, "e"))
	f, ctx := folderOf(t, e, base), t.Context()
	each(t, ErrNotEmpty, errorsOf(f.RemoveMany(ctx, []string{"d"}, false))...)
	each(t, fs.ErrNotExist, errorsOf(f.RemoveMany(ctx, []string{"d/none"}, true))...)
	each(t, ErrRoot, errorsOf(f.RemoveMany(ctx, []string{""}, true))...)
	none(t, errorsOf(f.RemoveMany(ctx, []string{"d/in", "d/in/x", "d/a", "d/a"}, false))...)
	none(t, errorsOf(f.RemoveMany(ctx, []string{"d/b", "d", "e", "way"}, true))...)
	if got := content(t, base); got != "out\nout/kept=kept\nroot\nroot/same -> d" {
		t.Errorf("there is\n%s", got)
	}
}

// A folder belongs to root alone while it is deleted, and gets its rights back if something of it stays.
func TestElevatedRemoveLocks(t *testing.T) {
	e, base := asRoot(t)
	root := filepath.Join(base, "root")
	if err := os.Chmod(filepath.Join(root, "e"), 0o777); err != nil {
		t.Fatal(err)
	}
	f, broken := folderOf(t, e, base), errors.New("broken off")
	locked := false
	setFault(t, func(step string) error {
		info, err := os.Lstat(filepath.Join(root, "e"))
		if err == nil && info.Mode().Perm() == 0o700 && !locked {
			locked = true
			return nil
		}
		if locked && err == nil && info.Mode().Perm() == 0o700 && step == "kit call" {
			setNoFault()
			return broken
		}
		return nil
	})
	each(t, broken, errorsOf(f.RemoveMany(t.Context(), []string{"e"}, true))...)
	if !locked {
		t.Error("the folder was open to all")
	}
	wantRights(t, root, map[string]fs.FileMode{"e": 0o777})
	if info, err := e.files.Lstat(t.Context(), filepath.Join(root, "e")); err != nil || info.UID != os.Getuid() {
		t.Errorf("%+v, %v", info, err)
	}
}

func TestElevatedLists(t *testing.T) {
	e, base := asRoot(t)
	root := filepath.Join(base, "root")
	if err := os.Chmod(filepath.Join(root, "d"), 0); err != nil {
		t.Fatal(err)
	}
	if _, _, err := open(t, root).List("d"); !Denied(err) {
		t.Errorf("%v", err)
	}
	f := folderOf(t, e, base)
	for _, rel := range []string{"d", "same"} {
		all, more, err := f.List(t.Context(), rel)
		if err != nil || more || len(all) != 3 || all[0].Name != "in" || all[0].Kind != KindDir || all[1].Size != 1 || all[1].Owner == "" {
			t.Errorf("%+v, %v, %v", all, more, err)
		}
	}
	for rel, want := range map[string]error{"way": ErrOutside, "../out": ErrOutside, "d/a": ErrKind, "none": fs.ErrNotExist} {
		if _, _, err := f.List(t.Context(), rel); !errors.Is(err, want) {
			t.Errorf("%s: %v", rel, err)
		}
	}
}

func TestElevatedListsLinks(t *testing.T) {
	e, base := asRoot(t)
	all, _, err := folderOf(t, e, base).List(t.Context(), "")
	if err != nil || len(all) != 4 {
		t.Fatalf("%+v, %v", all, err)
	}
	for _, one := range all {
		if one.Name == "way" && (one.OpenDir || one.Target != "../out") || one.Name == "same" && !one.OpenDir {
			t.Errorf("%+v", one)
		}
	}
}

func TestElevatedStaysInside(t *testing.T) {
	e, base := asRoot(t)
	ownTrash(t)
	f, ctx := folderOf(t, e, base), t.Context()
	out := filepath.Join(base, "out")
	for _, bad := range []string{"way/kept", "../out/kept", "/" + out + "/kept", "d/../../out/kept"} {
		_, created := f.Create(ctx, bad+"2", false)
		_, renamed := f.Rename(ctx, bad, "new")
		_, many := f.RenameMany(ctx, []NewName{{bad, "new"}})
		_, into := f.Move(ctx, []string{"d/a"}, filepath.Dir(bad), true, nil)
		for i, err := range append([]error{created, renamed, many, into, f.moves(ctx, "e", bad)},
			append(errorsOf(f.Trash(ctx, []string{bad})), errorsOf(f.RemoveMany(ctx, []string{bad}, true))...)...) {
			if err == nil {
				t.Errorf("%d went to %s", i, bad)
			}
		}
	}
	untouched(t, out)
	if f.Change() != nil {
		t.Error("something to undo")
	}
	way := f.way
	for _, name := range []string{out + "/kept", way.top() + "/way/kept", way.top() + "/../out/kept", way.top(), "/etc/hosts", "/etc/passwd"} {
		for i, err := range []error{
			way.Remove(ctx, name), way.Rename(ctx, name, way.top()+"/new"), way.RenameOver(ctx, way.top()+"/d/a", name),
			way.Create(ctx, name+"2", 0o600, strings.NewReader("")), way.Symlink(ctx, "x", name+"2"), way.Mkdir(ctx, name+"2", 0o700),
			way.Chmod(ctx, name, 0o777), way.Chown(ctx, name, 1, 1), erroneous(way.Open(ctx, name)),
		} {
			if err == nil && name != way.top() {
				t.Errorf("%d reached %s", i, name)
			}
		}
	}
	// The link itself may go, what it leads to stays.
	if _, err := f.Rename(ctx, "way", "away"); err != nil {
		t.Error(err)
	}
	none(t, f.moves(ctx, "d", "away"))
	none(t, errorsOf(f.Trash(ctx, []string{"d/away"}))...)
	for _, u := range e.Undo(ctx, way.top(), f.Change(), true) {
		none(t, u.Err)
	}
	if to, err := os.Readlink(filepath.Join(way.top(), "d", "away")); to != "../out" {
		t.Error(to, err)
	}
	untouched(t, out)
}

func erroneous[T any](_ T, err error) error { return err }

// Before each call of the kit in turn, the folder d gives way to a link that leads out.
func TestNoLinkComesBetweenWithMoreRights(t *testing.T) {
	ctx := context.Background()
	undo := func(do func(f *ElevatedFolder)) func(*Elevated, *ElevatedFolder) func() {
		return func(e *Elevated, f *ElevatedFolder) func() {
			do(f)
			return func() { e.Undo(ctx, f.way.top(), f.Change(), true) }
		}
	}
	now := func(do func(f *ElevatedFolder)) func(*Elevated, *ElevatedFolder) func() {
		return func(_ *Elevated, f *ElevatedFolder) func() { return func() { do(f) } }
	}
	carry := func(o TransferOrder) func(*Elevated, *ElevatedFolder) func() {
		return func(e *Elevated, f *ElevatedFolder) func() {
			o.From, o.To = f.way.top(), f.way.top()
			job, err := NewTransfer(o)
			none(t, err)
			return func() { _, _ = job.Run(ctx, e, quiet) }
		}
	}
	for name, prepare := range map[string]func(*Elevated, *ElevatedFolder) func(){
		"create":       now(func(f *ElevatedFolder) { _, _ = f.Create(ctx, "d/new", false) }),
		"rename":       now(func(f *ElevatedFolder) { _, _ = f.Rename(ctx, "d/a", "new") }),
		"rename many":  now(func(f *ElevatedFolder) { _, _ = f.RenameMany(ctx, []NewName{{"d/a", "b"}, {"d/b", "a"}}) }),
		"move out":     now(func(f *ElevatedFolder) { _ = f.moves(ctx, "e", "d/a") }),
		"replace":      now(func(f *ElevatedFolder) { _, _ = f.Move(ctx, []string{"e/a"}, "d", true, nil) }),
		"trash":        now(func(f *ElevatedFolder) { f.Trash(ctx, []string{"d/a", "d/in"}) }),
		"remove":       now(func(f *ElevatedFolder) { f.RemoveMany(ctx, []string{"d"}, true) }),
		"remove below": now(func(f *ElevatedFolder) { f.RemoveMany(ctx, []string{"d/in", "d/a"}, true) }),
		"list":         now(func(f *ElevatedFolder) { _, _, _ = f.List(ctx, "d") }),
		"copy out":     carry(TransferOrder{Paths: []string{"d"}, Into: "e"}),
		"copy in":      carry(TransferOrder{Paths: []string{"e/f"}, Into: "d"}),
		"move away":    carry(TransferOrder{Paths: []string{"d"}, Into: "disk", Move: true}),
		"undo rename":  undo(func(f *ElevatedFolder) { _, _ = f.Rename(ctx, "d/a", "new") }),
		"undo create":  undo(func(f *ElevatedFolder) { _, _ = f.Create(ctx, "d/new", true) }),
		"undo move":    undo(func(f *ElevatedFolder) { _ = f.moves(ctx, "e", "d/b") }),
		"undo trash":   undo(func(f *ElevatedFolder) { f.Trash(ctx, []string{"d/a"}) }),
	} {
		t.Run(name, func(t *testing.T) {
			for n, swaps := 1, true; swaps; n++ {
				swaps = swapOnce(t, n, prepare)
			}
		})
	}
}

func swapOnce(t *testing.T, n int, prepare func(*Elevated, *ElevatedFolder) func()) (swapped bool) {
	t.Helper()
	ownTrash(t)
	e, base := asRoot(t)
	root := filepath.Join(base, "root")
	for _, name := range []string{"a", "b", "in/x", "new"} { // so that each path leads somewhere outside
		put(t, base, "out/"+name, "outside")
	}
	put(t, root, "e/a", "e")
	put(t, root, "disk/x", "x")
	do := prepare(e, folderOf(t, e, base))
	before, step := content(t, filepath.Join(base, "out")), 0
	setFault(t, func(name string) error {
		if name != "kit call" {
			return nil
		}
		if step++; step == n {
			swapped = true
			if err := os.Rename(filepath.Join(root, "d"), filepath.Join(root, "was")); err != nil {
				return nil // the change itself has moved it
			}
			symlink(t, "../out", filepath.Join(root, "d"))
		}
		return nil
	})
	do()
	setNoFault()
	if after := content(t, filepath.Join(base, "out")); after != before {
		t.Errorf("a link before call %d changed the outside from\n%s\nto\n%s", n, before, after)
	}
	for _, dir := range []string{filepath.Join(root, "e"), filepath.Join(root, "disk"), rootsftp.Home(base)} {
		if strings.Contains(content(t, dir), "outside") {
			t.Errorf("a link before call %d took from outside", n)
		}
	}
	return swapped
}

func setNoFault() { fault = func(string) error { return nil } }

// The real service, here with the rights of the test.
func TestElevatedThroughOpenSSH(t *testing.T) {
	name := opensshService()
	if name == "" {
		t.Skip("no SFTP service of OpenSSH")
	}
	e, ctx := openssh(t, name), t.Context()
	_, dir, out := fenced(t)
	put(t, dir, "e/f/g", "g")
	f, err := e.Folder(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	_, created := f.Create(ctx, "d/new", false)
	_, again := f.Create(ctx, "d/new", false)
	_, renamed := f.Rename(ctx, "d/new", "z")
	_, taken := f.Rename(ctx, "d/a", "z")
	none(t, created, renamed)
	each(t, ErrExists, again, taken)
	many, err := f.RenameMany(ctx, []NewName{{"d/a", "z"}, {"d/z", "a"}})
	none(t, cmpErr(err, many))
	put(t, dir, "e/a", "old")
	moved, err := f.Move(ctx, []string{"d/a", "e/f"}, "e", true, nil)
	none(t, append(errorsOf(moved), err)...)
	for _, u := range e.Undo(ctx, dir, f.Change(), false) {
		if none(t, u.Err); u.Replaced != (u.Path == "e/a") {
			t.Errorf("%+v", u)
		}
	}
	all, _, err := f.List(ctx, "in")
	if err != nil || len(all) != 2 || all[0].Owner != "" {
		t.Errorf("%+v, %v", all, err)
	}
	for _, move := range []bool{false, true} {
		job, err := NewTransfer(TransferOrder{From: dir, To: dir, Into: "e", Paths: []string{"d"}, Move: move})
		none(t, err)
		none(t, job.pass(ctx, e, true, quiet))
		job.result().all(t)
	}
	none(t, errorsOf(f.RemoveMany(ctx, []string{"e/d", "way"}, true))...)
	wantContent(t, dir, "e", "e/d (2)", "e/d (2)/a=a", "e/d (2)/z=", "e/f", "e/f/g=g", "in -> d")
	untouched(t, out)
}
