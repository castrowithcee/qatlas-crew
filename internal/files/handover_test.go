package files

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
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
	for _, step := range []string{"hand over", "hand over sync"} {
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

// A second try takes only the same content for its own copy, and replaces an older one only if nobody has changed it.
func TestCopyingAgainWithinTheMachine(t *testing.T) {
	when := time.Unix(1_600_000_000, 0)
	for name, c := range map[string]struct {
		there  string
		former bool
		want   error
	}{
		"own copy":  {there: "content", want: ErrPresent},
		"other one": {there: "CONTENT", want: ErrExists},
		"older one": {there: "CONTENT", former: true},
	} {
		tr, to, dir, _ := copied(t)
		put(t, dir, "to/d/f", c.there)
		for _, f := range []string{"d/f", "to/d/f"} {
			if err := os.Chtimes(filepath.Join(dir, filepath.FromSlash(f)), when, when); err != nil {
				t.Fatal(err)
			}
		}
		o := &Original{Tree: tr, Path: "d/f", Revision: walkAll(t, tr, 1, "d/f")[0].Revision}
		if c.former {
			o.Former = o.Revision
		}
		in, err := to.Begin(Arrival{Path: "d/f", Size: 7, Modified: when, Again: true, Original: o})
		if c.want == nil && err == nil {
			in.Discard()
		} else if !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	tr, to, dir, _ := copied(t)
	put(t, dir, "to/d/f", "edited by the user")
	_, err := to.Begin(Arrival{Path: "d/f", Size: 7, Modified: when, Again: true,
		Original: &Original{Tree: tr, Path: "d/f", Revision: "x", Former: walkAll(t, tr, 1, "d/f")[0].Revision}})
	if !errors.Is(err, ErrExists) {
		t.Errorf("an edited copy: %v", err)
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
