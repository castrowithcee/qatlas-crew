package files

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// copied is a tree with the file d/f and its copy to/d/f as a transfer has made it.
func copied(t *testing.T) (tr, to *Tree, dir string, h Handed) {
	t.Helper()
	tr, dir = tree(t)
	put(t, dir, "d/f", "content")
	put(t, dir, "to/d/f", "content")
	to, err := tr.Sub("to")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = to.Close() })
	return tr, to, dir, Handed{Path: "d/f", To: "d/f", Kind: KindFile, Revision: walkAll(t, tr, 1, "d/f")[0].Revision}
}

func handOver(tr, to *Tree, h Handed) error { return tr.HandOver(to, []Handed{h})[0] }

func TestMoveToAnotherFileSystem(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "a", "a")
	put(t, dir, "to/b", "old")
	put(t, dir, "b", "new")
	setFault(t, func(step string) error {
		if step == "move" {
			return &os.LinkError{Op: "rename", Err: otherDevice}
		}
		return nil
	})
	out, err := tr.Move([]string{"a", "b"}, "to", true)
	if err != nil || !errors.Is(out[0].Err, ErrApart) || !errors.Is(out[1].Err, ErrApart) || errors.Is(out[1].Err, ErrAside) {
		t.Fatal(out, err)
	}
	if get(t, dir, "a") != "a" || get(t, dir, "b") != "new" || get(t, dir, "to/b") != "old" || len(names(t, dir+"/to")) != 1 {
		t.Error("lost or left behind")
	}
}

func TestHandOver(t *testing.T) {
	tr, to, dir, h := copied(t)
	if err := os.Chmod(filepath.Join(dir, "d", "f"), 0o440); err != nil {
		t.Fatal(err)
	}
	broken := errors.New("broken off")
	setFault(t, func(step string) error {
		if step == "hand over" {
			return broken
		}
		return nil
	})
	if err := handOver(tr, to, h); !errors.Is(err, broken) { // the copy is read-only already for the next try
		t.Error(err)
	}
	setFault(t, func(string) error { return nil })
	if err := handOver(tr, to, Handed{Path: "d", To: "d", Kind: KindDir}); !errors.Is(err, ErrNotEmpty) {
		t.Errorf("a folder with an entry: %v", err)
	}
	for range 2 { // an answer may have been lost
		if err := handOver(tr, to, h); err != nil {
			t.Fatal(err)
		}
	}
	if err := handOver(tr, to, Handed{Path: "d", To: "d", Kind: KindDir, Made: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "d")); !errors.Is(err, fs.ErrNotExist) || get(t, dir, "to/d/f") != "content" {
		t.Error("not moved", err)
	}
	if info, err := os.Stat(filepath.Join(dir, "to", "d", "f")); err != nil || info.Mode().Perm()&0o222 != 0 {
		t.Error(info.Mode(), err)
	}
}

// Whatever is not exactly as it was copied stays.
func TestHandOverKeepsTheOriginal(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(dir string, h *Handed) error
		want error
	}{
		"changed": {func(dir string, _ *Handed) error {
			return os.Chtimes(filepath.Join(dir, "d", "f"), time.Time{}, time.Unix(1, 0))
		}, ErrStale},
		"another kind": {func(_ string, h *Handed) error { h.Kind = KindDir; return nil }, ErrStale},
		"no copy":      {func(dir string, _ *Handed) error { return os.Remove(filepath.Join(dir, "to", "d", "f")) }, ErrNoCopy},
		"short copy":   {func(dir string, _ *Handed) error { return os.Truncate(filepath.Join(dir, "to", "d", "f"), 3) }, ErrNoCopy},
		"itself": {func(dir string, _ *Handed) error {
			f := filepath.Join(dir, "to", "d", "f")
			return errors.Join(os.Remove(f), os.Link(filepath.Join(dir, "d", "f"), f))
		}, ErrNoCopy},
		"outside": {func(_ string, h *Handed) error { h.To = "../d/f"; return nil }, ErrOutside},
	} {
		t.Run(name, func(t *testing.T) {
			tr, to, dir, h := copied(t)
			if err := c.do(dir, &h); err != nil {
				t.Fatal(err)
			}
			if err := handOver(tr, to, h); !errors.Is(err, c.want) {
				t.Errorf("%v, want %v", err, c.want)
			}
			if get(t, dir, "d/f") != "content" {
				t.Error("the original is gone")
			}
		})
	}
}

func TestHandOverKeepsTheOnlyCopy(t *testing.T) {
	for _, gone := range []string{"before", "meanwhile"} { // then the copy is the only one
		tr, to, dir, h := copied(t)
		original := filepath.Join(dir, "d", "f")
		if gone == "before" {
			if err := os.Remove(original); err != nil {
				t.Fatal(err)
			}
		}
		setFault(t, func(step string) error {
			if step != "hand over folder" {
				return nil
			}
			_ = os.Remove(original)
			return errors.New("broken off")
		})
		_ = handOver(tr, to, h)
		if get(t, dir, "to/d/f") != "content" {
			t.Errorf("%s: nothing is left", gone)
		}
	}
}

func TestHandOverMakesACopyAnew(t *testing.T) {
	for _, step := range []string{"hand over", "hand over sync", "hand over folder"} {
		tr, to, dir, h := copied(t)
		setFault(t, func(s string) error {
			if s == step {
				return errors.New("broken off")
			}
			return nil
		})
		if err := handOver(tr, to, h); err == nil || get(t, dir, "d/f") != "content" {
			t.Errorf("%s: %v", step, err)
		}
		// A copy that did not reach the disk is made anew.
		if _, err := os.Lstat(filepath.Join(dir, "to", "d", "f")); (err == nil) != (step == "hand over") {
			t.Errorf("%s: the copy: %v", step, err)
		}
	}
	tr, to, dir, h := copied(t)
	setFault(t, func(s string) error {
		if s == "hand over" { // somebody removes the copy at the last moment
			return os.Remove(filepath.Join(dir, "to", "d", "f"))
		}
		return nil
	})
	if err := handOver(tr, to, h); !errors.Is(err, ErrNoCopy) || get(t, dir, "d/f") != "content" {
		t.Error(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, "to", "d")); err != nil {
		t.Fatal(err)
	}
	if err := handOver(tr, to, h); !errors.Is(err, ErrNoCopy) {
		t.Errorf("without its folder: %v", err)
	}
}

func TestNarrowed(t *testing.T) {
	for mode, want := range map[fs.FileMode]fs.FileMode{
		0o640: 0o600, 0o664: 0o644, 0o755: 0o755, 0o770: 0o700, 0o604: 0o600, 0o751: 0o711, 0o755 | fs.ModeSetgid: 0o755,
	} {
		if got := narrowed(mode); got != want {
			t.Errorf("%v: %v, want %v", mode, got, want)
		}
	}
}

// A second try takes only the same content for its own copy, and replaces an older one only if it is still that.
func TestCopyingAgainWithinTheMachine(t *testing.T) {
	when := time.Unix(1_600_000_000, 0)
	tr, dir := tree(t)
	put(t, dir, "f", "content")
	put(t, dir, "to/f", "CONTENT")
	for _, f := range []string{"f", "to/f"} {
		if err := os.Chtimes(filepath.Join(dir, filepath.FromSlash(f)), when, when); err != nil {
			t.Fatal(err)
		}
	}
	to, err := tr.Sub("to")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = to.Close() }()
	try := func(former string, replace bool) (string, error) {
		t.Helper()
		o := &Original{Tree: tr, Path: "f", Revision: walkAll(t, tr, 1, "f")[0].Revision, Former: former}
		in, err := to.Begin(Arrival{Path: "f", Size: 7, Modified: when, Mode: 0o600, Again: true, Replace: replace, Original: o})
		if err != nil {
			return "", err
		}
		return in.Name(), errors.Join(in.Write([]byte(get(t, dir, "f")), 0), in.Commit())
	}
	if _, err := try("", false); !errors.Is(err, ErrExists) {
		t.Errorf("another file of the same size and time: %v", err)
	}
	if err := os.Chmod(filepath.Join(dir, "to", "f"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err = try("", true); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(dir, "to", "f")); err != nil || runtime.GOOS != "windows" && info.Mode() != 0o600 {
		t.Errorf("the rights of what it replaced: %v, %v", info.Mode(), err)
	}
	if _, err := try("", false); !errors.Is(err, ErrPresent) || to.NameOf(Arrival{Path: "f", Size: 7, Modified: when}) == "" {
		t.Errorf("its own copy: %v", err)
	}
}

func TestCopyingAnewWhatChanged(t *testing.T) {
	when := time.Unix(1_600_000_000, 0)
	tr, dir := tree(t)
	put(t, dir, "f", "content")
	o := &Original{Tree: tr, Path: "f", Revision: "x"}
	a := Arrival{Path: "to", Size: 7, Modified: when, Mode: 0o600, Original: o}
	in, err := tr.Begin(a)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(in.Write([]byte("content"), 0), in.Commit()); err != nil {
		t.Fatal(err)
	}
	a.Again, o.Former = true, in.Name()
	if in, err = tr.Begin(a); err != nil {
		t.Fatalf("its own copy %q is not replaced: %v", o.Former, err)
	}
	in.Discard()
	put(t, dir, "other", "foreign")
	if err := errors.Join(os.Chtimes(filepath.Join(dir, "other"), when, when),
		os.Rename(filepath.Join(dir, "other"), filepath.Join(dir, "to"))); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.Begin(a); !errors.Is(err, ErrExists) {
		t.Errorf("a foreign file of the same size and time: %v", err)
	}
}

// What holds the original is never joined with it.
func TestMoveNeverReplacesWhatHoldsIt(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "m/m/z", "z")
	info, err := os.Lstat(filepath.Join(dir, "m", "m"))
	if err != nil {
		t.Fatal(err)
	}
	for _, replace := range []bool{false, true} {
		if err := tr.place("m/m", "m", info, replace, true, nil); !errors.Is(err, ErrHolds) {
			t.Error(err)
		}
	}
}
