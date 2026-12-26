package files

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// walkAll collects what Walk finds, in pages of so many entries.
func walkAll(t *testing.T, tr *Tree, page int, paths ...string) (all []Walked) {
	t.Helper()
	for from := (Place{}); ; {
		n := 0
		next, err := tr.Walk(context.Background(), paths, from, func(e Walked) bool {
			if n == page {
				return false
			}
			n++
			all = append(all, e)
			return true
		})
		if err != nil {
			t.Fatal(err)
		}
		if next == nil {
			return all
		}
		from = *next
	}
}

func TestWalk(t *testing.T) {
	tr, dir := tree(t)
	for _, f := range []string{"a/b/c.txt", "a/b.txt", "a/z/y/x", "single"} {
		write(t, filepath.Join(dir, filepath.FromSlash(f)), []byte(f))
	}
	put(t, filepath.Join(dir, "a"), partPrefix+"x"+partSuffix, "on its way")
	if err := os.Mkdir(filepath.Join(dir, "a", "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	want := []string{"0:", "0:b", "0:b.txt", "0:b/c.txt", "0:empty", "0:z", "0:z/y", "0:z/y/x", "1:", "2:"}
	for _, page := range []int{1, 2, 3, 100} {
		var got []string
		for _, e := range walkAll(t, tr, page, "a", "single", "gone") {
			got = append(got, fmt.Sprintf("%d:%s", e.Index, e.Path))
			if (e.Problem != nil) != (e.Index == 2) || e.Kind == KindFile && e.Size == 0 {
				t.Errorf("%+v", e)
			}
		}
		slices.Sort(got) // each folder still comes before what it holds, see Receive below
		if !slices.Equal(got, want) {
			t.Errorf("pages of %d: %v", page, got)
		}
	}
}

func TestWalkFollowsNoLink(t *testing.T) {
	tr, dir := tree(t)
	write(t, filepath.Join(dir, "real", "f"), nil)
	outside := t.TempDir()
	write(t, filepath.Join(outside, "secret"), nil)
	link(t, "../real", filepath.Join(dir, "real", "loop"))
	link(t, outside, filepath.Join(dir, "real", "out"))
	got := walkAll(t, tr, 100, "real")
	if len(got) != 4 || got[2].Kind != KindLink || got[2].Target != "../real" || got[3].Target != filepath.ToSlash(outside) {
		t.Errorf("%+v", got)
	}
	if _, err := tr.ReadPart("real/loop", "", 0, 0); !errors.Is(err, ErrChanged) {
		t.Errorf("read a link: %v", err)
	}
}

func TestReadPart(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "f", "0123456789")
	e := walkAll(t, tr, 1, "f")[0]
	if b, err := tr.ReadPart("f", e.Revision, 4, 3); err != nil || string(b) != "456" {
		t.Errorf("%q, %v", b, err)
	}
	for _, c := range []struct{ offset, size int }{{8, 3}, {-1, 2}, {11, 0}} {
		if _, err := tr.ReadPart("f", e.Revision, int64(c.offset), c.size); !errors.Is(err, ErrChanged) {
			t.Errorf("%+v: %v", c, err)
		}
	}
	setFault(t, func(step string) error { // another program writes while it is read
		if step == "read" {
			put(t, dir, "f", "9876543210+")
		}
		return nil
	})
	if _, err := tr.ReadPart("f", e.Revision, 0, 10); !errors.Is(err, ErrChanged) {
		t.Errorf("changed meanwhile: %v", err)
	}
}

// take makes a whole file.
func take(tr *Tree, a Arrival, data string) error {
	a.Size = int64(len(data))
	in, err := tr.Begin(a)
	if err != nil {
		return err
	}
	if data != "" {
		if err := in.Write([]byte(data), 0); err != nil {
			in.Discard()
			return err
		}
	}
	return in.Commit()
}

func TestArrivalStaysInside(t *testing.T) {
	outside := t.TempDir()
	top, dir := tree(t)
	write(t, filepath.Join(dir, "into", "real", "f"), []byte("old"))
	link(t, outside, filepath.Join(dir, "into", "out"))
	link(t, "real", filepath.Join(dir, "into", "near"))
	link(t, "..", filepath.Join(dir, "into", "up"))
	tr, err := top.Sub("into")
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()
	for _, p := range []string{"../x", "/x", "", "a//b", "./x", "out/x", "near/f", "up/x", "real/../../x", "real/f/x", "a\x00b", "bad\x1bname"} {
		a := Arrival{Path: p, Replace: true, Target: "t"}
		if err := take(tr, a, "new"); err == nil {
			t.Errorf("file %q was taken", p)
		}
		if err := tr.MakeLink(a); err == nil {
			t.Errorf("link %q was taken", p)
		}
		if _, err := tr.MakeFolder(a); err == nil {
			t.Errorf("folder %q was taken", p)
		}
	}
	if len(names(t, outside)) != 0 || get(t, dir, "into/real/f") != "old" {
		t.Error("something came through")
	}
	// The link itself is replaced, not what it leads to.
	if err := take(tr, Arrival{Path: "near", Replace: true}, "new"); err != nil || get(t, dir, "into/near") != "new" {
		t.Errorf("%v", err)
	}
	if info, err := os.Lstat(filepath.Join(dir, "into", "near")); err != nil || !info.Mode().IsRegular() {
		t.Errorf("%v %v", info, err)
	}
	for _, target := range []string{"", "a\x00", "\xff", strings.Repeat("a", maxTarget+1)} {
		if err := tr.MakeLink(Arrival{Path: "l", Target: target}); !errors.Is(err, errTarget) {
			t.Errorf("target %.10q: %v", target, err)
		}
	}
}

func TestArrivalNeverReplacesUnasked(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "f", "old")
	write(t, filepath.Join(dir, "d", "kept"), nil)
	when := time.Unix(1_600_000_000, 0)
	for _, a := range []Arrival{{Path: "f"}, {Path: "f", Again: true, Modified: when}} {
		if err := take(tr, a, "new"); !errors.Is(err, ErrExists) {
			t.Errorf("%+v: %v", a, err)
		}
	}
	if err := take(tr, Arrival{Path: "d", Replace: true}, "new"); !errors.Is(err, ErrOtherKind) {
		t.Errorf("folder replaced: %v", err)
	}
	if err := tr.MakeLink(Arrival{Path: "d", Target: "x", Replace: true}); !errors.Is(err, ErrOtherKind) {
		t.Errorf("folder replaced by a link: %v", err)
	}
	if _, err := tr.MakeFolder(Arrival{Path: "f", Replace: true}); !errors.Is(err, ErrOtherKind) {
		t.Errorf("file replaced by a folder: %v", err)
	}
	if made, err := tr.MakeFolder(Arrival{Path: "d"}); made || err != nil || get(t, dir, "d/kept") != "" {
		t.Errorf("a folder is joined: %v %v", made, err)
	}
	if got := names(t, dir); !slices.Equal(got, []string{"d", "f"}) {
		t.Errorf("left: %v", got)
	}
}

func TestNameTakenOnTheWay(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "f", "old")
	in, err := tr.Begin(Arrival{Path: "g", Size: 3})
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, "g", "theirs")
	if err := errors.Join(in.Write([]byte("new"), 0)); err != nil {
		t.Fatal(err)
	}
	if err := in.Commit(); !errors.Is(err, ErrExists) || get(t, dir, "g") != "theirs" {
		t.Errorf("%v", err)
	}
	if in, err = tr.Begin(Arrival{Path: "f", Size: 3, Replace: true}); err != nil {
		t.Fatal(err)
	}
	put(t, dir, "f", "theirs too")
	_ = in.Write([]byte("new"), 0)
	if err := in.Commit(); !errors.Is(err, ErrMeanwhile) || get(t, dir, "f") != "theirs too" {
		t.Errorf("%v", err)
	}
	if got := names(t, dir); !slices.Equal(got, []string{"f", "g"}) {
		t.Errorf("left: %v", got)
	}
}

func TestArrivalRightsAndTime(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "old", "old")
	if err := os.Chmod(filepath.Join(dir, "old"), 0o640); err != nil {
		t.Fatal(err)
	}
	when := time.Unix(1_600_000_000, 0)
	mode := func(name string) fs.FileMode {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if !info.ModTime().Equal(when) {
			t.Errorf("%s has the time %v", name, info.ModTime())
		}
		return info.Mode().Perm()
	}
	for name, a := range map[string]Arrival{
		"old": {Mode: 0o755, Replace: true}, "run": {Mode: 0o755}, "secret": {Mode: 0o600}, "fixed": {Mode: 0o444},
	} {
		a.Path, a.Modified = name, when
		if err := take(tr, a, "new"); err != nil {
			t.Fatal(name, err)
		}
	}
	if err := take(tr, Arrival{Path: "run", Modified: when, Again: true}, "new"); !errors.Is(err, ErrPresent) {
		t.Errorf("a second try: %v", err)
	}
	old, run, secret, fixed := mode("old"), mode("run"), mode("secret"), mode("fixed")
	if runtime.GOOS != "windows" && (old != 0o640 || run&0o100 == 0 || secret != 0o600 || fixed&0o600 != 0o400) {
		t.Errorf("modes %v %v %v %v", old, run, secret, fixed)
	}
}

func TestFolderIsLockedAtTheEnd(t *testing.T) {
	tr, dir := tree(t)
	when := time.Unix(1_600_000_000, 0)
	if _, err := tr.MakeFolder(Arrival{Path: "d", Mode: 0o500}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []fs.FileMode{0, 0o500} { // 0 is not known
		if err := tr.StampFolder(Arrival{Path: "d", Mode: want, Modified: when}); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(filepath.Join(dir, "d"))
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm() & 0o700; !info.ModTime().Equal(when) || runtime.GOOS != "windows" && got != cmp.Or(want, 0o700) {
			t.Errorf("the folder has %v, %v", got, info.ModTime())
		}
	}
}

// Whatever fails, the old entry stays and nothing half is left.
func TestArrivalBrokenOffAtEveryStep(t *testing.T) {
	broken := &fs.PathError{Op: "write", Path: "x", Err: noRoom[0]}
	for _, step := range []string{"create", "attributes", "write", "chmod", "sync", "close", "rename"} {
		tr, dir := tree(t)
		put(t, dir, "f", "old")
		setFault(t, func(s string) error {
			if s == step {
				return broken
			}
			return nil
		})
		if err := take(tr, Arrival{Path: "f", Replace: true}, "new"); !errors.Is(err, ErrNoRoom) {
			t.Errorf("%s: %v", step, err)
		}
		if step != "attributes" {
			if err := take(tr, Arrival{Path: "g"}, "new"); !errors.Is(err, ErrNoRoom) {
				t.Errorf("%s: %v", step, err)
			}
		}
		if got := names(t, dir); get(t, dir, "f") != "old" || !slices.Equal(got, []string{"f"}) {
			t.Errorf("%s: %q, %v", step, get(t, dir, "f"), got)
		}
	}
}

func begin(t *testing.T, tr *Tree, size int64) *Incoming {
	t.Helper()
	in, err := tr.Begin(Arrival{Path: "f", Size: size})
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func TestPartsInAnyOrder(t *testing.T) {
	tr, dir := tree(t)
	in := begin(t, tr, 10)
	if err := errors.Join(in.Write([]byte("789"), 7), in.Zeros(3, 4), in.Write([]byte("0123"), 0)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ size, offset int64 }{{1, 10}, {2, 9}, {0, 3}, {1, -1}, {1 << 62, 1 << 62}} {
		if err := in.Zeros(c.size, c.offset); err == nil {
			t.Errorf("%+v was taken", c)
		}
	}
	if err := in.Commit(); err != nil || get(t, dir, "f") != "0123\x00\x00\x00789" {
		t.Errorf("%v %q", err, get(t, dir, "f"))
	}
}

func TestPartsWithGapsAndOverlaps(t *testing.T) {
	tr, dir := tree(t)
	for _, at := range []int64{0, 3, 4, 9} { // over what is there already
		in := begin(t, tr, 10)
		if err := errors.Join(in.Zeros(2, 0), in.Zeros(5, 4)); err != nil {
			t.Fatal(err)
		}
		if err := in.Zeros(min(2, 10-at), at); (err == nil) != (at == 9) {
			t.Errorf("a part at %d: %v", at, err)
		}
		if in.Commit() == nil || len(names(t, dir)) != 0 {
			t.Errorf("a file with a gap has its name: %v", names(t, dir))
		}
	}
	in := begin(t, tr, 10)
	if err := errors.Join(in.Write([]byte("56789"), 5), in.Write([]byte("012"), 0)); err != nil {
		t.Fatal(err)
	}
	if err := in.Commit(); !errors.Is(err, ErrIncomplete) || len(names(t, dir)) != 0 {
		t.Errorf("a file with a gap: %v %v", err, names(t, dir))
	}
	if in.Write([]byte("x"), 3) == nil || in.Commit() == nil {
		t.Error("the file is still open")
	}
	in.Discard()
}

// Offsets beyond 32 bits. The parts between are holes, so nothing large is written where the system knows them.
func TestLargeOffsets(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the system fills the space before the last part")
	}
	const size = 5 << 30
	tr, dir := tree(t)
	in, err := tr.Begin(Arrival{Path: "f", Size: size})
	if err != nil {
		t.Skipf("no room for a large file here: %v", err)
	}
	if err := errors.Join(in.Write([]byte("end"), size-3), in.Zeros(size-3, 0), in.Commit()); err != nil {
		t.Fatal(err)
	}
	e := walkAll(t, tr, 1, "f")[0]
	b, err := tr.ReadPart("f", e.Revision, size-5, 5)
	if err != nil || !bytes.Equal(b, []byte("\x00\x00end")) || e.Size != size {
		t.Errorf("%q %v %d", b, err, e.Size)
	}
	_ = os.Remove(filepath.Join(dir, "f"))
}

func TestFreeNames(t *testing.T) {
	tr, dir := tree(t)
	for _, f := range []string{"a.txt", "a 2.txt", ".env", "v1.2/x"} {
		write(t, filepath.Join(dir, filepath.FromSlash(f)), nil)
	}
	long := strings.Repeat("ü", 126) + ".md"
	put(t, dir, long, "")
	names := []string{"a.txt", "a.txt", "a 3.txt", ".env", "v1.2", "new", long}
	got := tr.Free(names)
	want := []string{"a 4.txt", "a 5.txt", "a 3 2.txt", ".env 2", "v1.2 2", "new 2", strings.Repeat("ü", 125) + " 2.md"}
	for i, w := range want {
		if taken := names[i] != "new" && names[i] != "a 3.txt"; got[i].Free != w || (got[i].Kind != "") != taken {
			t.Errorf("%s: %+v, want %s", names[i], got[i], w)
		}
	}
}

func TestArrivalNames(t *testing.T) {
	tr, _ := tree(t)
	for _, name := range []string{"a:b", "nul", "x/con.txt", "dot.", `a\b`, "what?"} {
		err := take(tr, Arrival{Path: name}, "")
		if runtime.GOOS == "windows" && !errors.Is(err, ErrName) {
			t.Errorf("%s: %v", name, err)
		}
		if runtime.GOOS != "windows" && err != nil && !strings.Contains(name, "/") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := copyError(&fs.PathError{Err: badName[0]}); !errors.Is(err, ErrName) {
		t.Errorf("%v", err)
	}
	if err := copyError(&fs.PathError{Err: syscall.EACCES}); !errors.Is(err, ErrReadOnly) {
		t.Errorf("%v", err)
	}
}
