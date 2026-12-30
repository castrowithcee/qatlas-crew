package files

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// carry runs a new transfer below dir.
func carry(t *testing.T, o TransferOrder) (*Transfer, TransferResult) {
	t.Helper()
	tr, err := NewTransfer(o)
	if err != nil {
		t.Fatal(err)
	}
	return tr, again(t, tr)
}

func again(t *testing.T, tr *Transfer) TransferResult {
	t.Helper()
	out, err := tr.Run(context.Background(), nil, func(TransferState) {})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// all checks that everything is there and returns the new paths.
func (r TransferResult) all(t *testing.T) (to []string) {
	t.Helper()
	for _, e := range r.Entries {
		if !e.Done || e.To == "" {
			t.Errorf("%+v", e)
		}
		to = append(to, e.To)
	}
	if len(r.Left) > 0 {
		t.Errorf("left out: %v", r.Left)
	}
	return to
}

func wantContent(t *testing.T, dir string, want ...string) {
	t.Helper()
	slices.Sort(want)
	got := strings.Split(content(t, dir), "\n")
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("there is\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// otherDisk lets the next direct move of an entry fail as to another file system.
func otherDisk(t *testing.T) {
	first := true
	setFault(t, func(step string) error {
		if step == "kit rename" && first {
			first = false
			return otherDevice
		}
		return nil
	})
}

func TestTransferCopies(t *testing.T) {
	_, dir := tree(t)
	put(t, dir, "a.txt", "a")
	put(t, dir, "d/in/b", "b")
	put(t, dir, "to/x", "x")
	if err := os.Mkdir(filepath.Join(dir, "none"), 0o700); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(dir, "a.txt"), old, old); err != nil {
		t.Fatal(err)
	}
	var last TransferState
	tr, err := NewTransfer(TransferOrder{From: dir, To: dir, Into: "to", Paths: []string{"a.txt", "d", "d/in/b", "none"}})
	if err != nil {
		t.Fatal(err)
	}
	out, err := tr.Run(context.Background(), nil, func(s TransferState) { last = s })
	if err != nil {
		t.Fatal(err)
	}
	if got := out.all(t); !slices.Equal(got, []string{"to/a.txt", "to/d", "to/d/in/b", "to/none"}) {
		t.Errorf("%q", got)
	}
	if want := (TransferCount{Entries: 5, Bytes: 2}); last.All != want || last.Done != want {
		t.Errorf("%+v", last)
	}
	wantContent(t, dir, "a.txt=a", "d", "d/in", "d/in/b=b", "none", "to", "to/x=x", "to/a.txt=a", "to/d", "to/d/in",
		"to/d/in/b=b", "to/none")
	if info, err := os.Stat(filepath.Join(dir, "to", "a.txt")); err != nil || !info.ModTime().Equal(old) {
		t.Error(info, err)
	}
}

func TestTransferPutsACopyBeside(t *testing.T) {
	_, dir := tree(t)
	put(t, dir, "a.txt", "a")
	put(t, dir, "d/b", "b")
	order := TransferOrder{From: dir, To: dir, Paths: []string{"a.txt", "d"}, Taken: Replace, Asked: []string{"a.txt", "d"}}
	tr, err := NewTransfer(order)
	if err != nil {
		t.Fatal(err)
	}
	if taken, err := tr.Taken(context.Background(), nil); err != nil || len(taken) != 0 {
		t.Error("asks about the entry itself", taken, err)
	}
	if got := again(t, tr).all(t); !slices.Equal(got, []string{"a (2).txt", "d (2)"}) {
		t.Errorf("%q", got)
	}
	wantContent(t, dir, "a.txt=a", "a (2).txt=a", "d", "d/b=b", "d (2)", "d (2)/b=b")
}

func TestTransferNamesThatAreTaken(t *testing.T) {
	for _, c := range []struct {
		taken Decision
		asked []string
		want  []string
		done  bool
	}{
		{KeepBoth, []string{"a.txt", "d"}, []string{"to/a (2).txt=new", "to/a.txt=old", "to/d", "to/d (2)", "to/d (2)/b=new",
			"to/d/b=old", "to/d/c=c"}, true},
		{Replace, []string{"a.txt", "d"}, []string{"to/a.txt=new", "to/d", "to/d/b=new", "to/d/c=c"}, true},
		{Skip, []string{"a.txt", "d"}, []string{"to/a.txt=old", "to/d", "to/d/b=old", "to/d/c=c"}, false},
		// Nobody was asked about d, which another program has made meanwhile.
		{Replace, []string{"a.txt"}, []string{"to/a.txt=new", "to/d", "to/d (2)", "to/d (2)/b=new", "to/d/b=old", "to/d/c=c"}, true},
	} {
		_, dir := tree(t)
		put(t, dir, "from/a.txt", "new")
		put(t, dir, "from/d/b", "new")
		put(t, dir, "to/a.txt", "old")
		put(t, dir, "to/d/b", "old")
		put(t, dir, "to/d/c", "c")
		tr, err := NewTransfer(TransferOrder{From: dir, To: dir, Into: "to", Paths: []string{"from/a.txt", "from/d"}, Taken: c.taken, Asked: c.asked})
		if err != nil {
			t.Fatal(err)
		}
		if taken, err := tr.Taken(context.Background(), nil); err != nil || !slices.Equal(taken, []TakenName{{"a.txt", KindFile}, {"d", KindDir}}) {
			t.Error(taken, err)
		}
		out := again(t, tr)
		for _, e := range out.Entries {
			if e.Done != c.done || e.Skipped == c.done {
				t.Errorf("%+v", e)
			}
		}
		if len(out.Left) != 0 || c.taken == Skip && out.Change != nil {
			t.Errorf("%+v", out)
		}
		wantContent(t, dir, append(c.want, "from", "from/a.txt=new", "from/d", "from/d/b=new", "to")...)
	}
}

func TestTransferOfTwoWithOneName(t *testing.T) {
	_, dir := tree(t)
	put(t, dir, "x/a", "x")
	put(t, dir, "y/a", "y")
	put(t, dir, "to/a", "old")
	_, out := carry(t, TransferOrder{From: dir, To: dir, Into: "to", Paths: []string{"x/a", "y/a"}, Taken: Replace, Asked: []string{"a"}})
	if got := out.all(t); !slices.Equal(got, []string{"to/a", "to/a (2)"}) {
		t.Errorf("%q", got)
	}
	wantContent(t, filepath.Join(dir, "to"), "a=x", "a (2)=y")
}

func TestTransferReplacesNoOtherKind(t *testing.T) {
	_, dir := tree(t)
	put(t, dir, "d/x/in", "in")
	put(t, dir, "to/d/x", "a file")
	put(t, dir, "to/d/y", "y")
	_, out := carry(t, TransferOrder{From: dir, To: dir, Into: "to", Paths: []string{"d"}, Taken: Replace, Asked: []string{"d"}})
	if len(out.Left) != 1 || out.Left[0] != (Untransferred{"d/x", ErrOtherKind}) || out.Entries[0].Done {
		t.Errorf("%+v", out)
	}
	wantContent(t, filepath.Join(dir, "to"), "d", "d/x=a file", "d/y=y")
}

func TestTransferBetweenTwoFolders(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	put(t, from, "d/a", "a")
	put(t, to, "in/x", "x")
	symlink(t, "a", filepath.Join(from, "d", "link"))
	_, out := carry(t, TransferOrder{From: from, To: to, Into: "in", Paths: []string{"d"}})
	out.all(t)
	wantContent(t, to, "in", "in/x=x", "in/d", "in/d/a=a", "in/d/link -> a")
	wantContent(t, from, "d", "d/a=a", "d/link -> a")

	// One within the other, in both directions.
	_, out = carry(t, TransferOrder{From: filepath.Join(from, "d"), To: from, Paths: []string{"a"}})
	out.all(t)
	_, out = carry(t, TransferOrder{From: from, To: filepath.Join(from, "d"), Paths: []string{"a"}, Taken: Replace, Asked: []string{"a"}})
	out.all(t)
	wantContent(t, from, "a=a", "d", "d/a=a", "d/link -> a")
	if _, err := NewTransfer(TransferOrder{From: from, To: to, Paths: []string{"d"}, Move: true}); err == nil {
		t.Error("moves between them")
	}
}

func TestTransferStaysInside(t *testing.T) {
	tr, dir, out := fenced(t)
	_ = tr
	other := t.TempDir()
	for _, o := range []TransferOrder{
		{From: dir, To: dir, Paths: []string{"way/kept"}},
		{From: dir, To: dir, Paths: []string{"../out/kept"}},
		{From: dir, To: other, Paths: []string{"way/kept"}},
		{From: dir, To: dir, Paths: []string{"way/kept"}, Move: true},
		{From: dir, To: dir, Paths: []string{""}},
	} {
		_, got := carry(t, o)
		if len(got.Left) != 1 || got.Entries[0].To != "" || got.Change != nil {
			t.Errorf("%+v: %+v", o, got)
		}
	}
	for _, o := range []TransferOrder{
		{From: dir, To: dir, Into: "way", Paths: []string{"d"}},
		{From: other, To: dir, Into: "way", Paths: []string{"d"}},
		{From: dir, To: dir, Into: "../out", Paths: []string{"d"}},
	} {
		tr, err := NewTransfer(o)
		if err == nil {
			_, err = tr.Run(context.Background(), nil, func(TransferState) {})
		}
		if err == nil {
			t.Errorf("%+v went out", o)
		}
	}
	// The link itself goes along, not what it leads to.
	_, got := carry(t, TransferOrder{From: dir, To: other, Paths: []string{"way", "in/a"}})
	got.all(t)
	wantContent(t, other, "a=a", "way -> ../out")
	untouched(t, out)
}

func TestNoLinkComesBetweenATransfer(t *testing.T) {
	for _, move := range []bool{false, true} {
		for _, o := range []TransferOrder{{Paths: []string{"d/a"}}, {Paths: []string{"d"}, Into: "e"}, {Paths: []string{"e/f"}, Into: "d"}} {
			swapped(t, func(tr *Tree) func() {
				put(t, tr.dir, "e/f", "f")
				o.From, o.To, o.Move = tr.dir, tr.dir, move
				job, err := NewTransfer(o)
				if err != nil {
					t.Fatal(err)
				}
				return func() {
					_, _ = job.Run(context.Background(), nil, func(TransferState) {})
					if strings.Contains(content(t, filepath.Join(tr.dir, "e")), "outside") {
						t.Error("copied from outside")
					}
				}
			})
		}
	}
}

func TestTransferIntoItself(t *testing.T) {
	_, dir := tree(t)
	put(t, dir, "d/in/x", "x")
	for _, move := range []bool{false, true} {
		_, out := carry(t, TransferOrder{From: dir, To: dir, Into: "d/in", Paths: []string{"d"}, Move: move})
		if len(out.Left) != 1 || out.Left[0].Err != ErrIntoItself {
			t.Errorf("%+v", out)
		}
	}
	wantContent(t, dir, "d", "d/in", "d/in/x=x")
}

// breakAt stops a transfer or lets it fail at one of its steps, counted from 1. With move the folder is on another file
// system. It reports whether there was such a step.
func breakAt(t *testing.T, tr *Transfer, move, stop bool, n int) (out TransferResult, seen bool) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	step, first := 0, move
	setFault(t, func(name string) error {
		if name == "kit rename" && first {
			first = false
			return otherDevice
		}
		if name == "kit publish" || name == "kit rename" || strings.HasPrefix(name, "hand over") {
			step++
		}
		if step != n || seen {
			return nil
		}
		if seen = true; stop {
			cancel()
			return nil
		}
		return errors.New("broken off")
	})
	defer setFault(t, func(string) error { return nil })
	out, err := tr.Run(ctx, nil, func(TransferState) {})
	if err != nil {
		t.Fatal(err)
	}
	return out, seen
}

// brokenOff breaks a transfer of the folder d off at one step. No half file is left, and a second run ends it.
func brokenOff(t *testing.T, move, stop bool, n int) (seen bool) {
	_, dir := tree(t)
	put(t, dir, "d/a", "a")
	put(t, dir, "d/b", "b")
	put(t, dir, "to/x", "x")
	tr, err := NewTransfer(TransferOrder{From: dir, To: dir, Into: "to", Paths: []string{"d"}, Move: move})
	if err != nil {
		t.Fatal(err)
	}
	out, seen := breakAt(t, tr, move, stop, n)
	if got := content(t, dir) + "\n"; strings.Contains(got, ".qcrew-") || strings.Contains(got, "=\n") {
		t.Errorf("left\n%s", got)
	}
	if !out.Entries[0].Done {
		if get(t, dir, "d/a") != "a" || get(t, dir, "d/b") != "b" {
			t.Errorf("the originals are touched: %+v", out)
		}
		again(t, tr).all(t)
	}
	want := []string{"to", "to/x=x", "to/d", "to/d/a=a", "to/d/b=b"}
	if !move {
		want = append(want, "d", "d/a=a", "d/b=b")
	}
	wantContent(t, dir, want...)
	return seen
}

func TestTransferBrokenOffAtEveryStep(t *testing.T) {
	for _, move := range []bool{false, true} {
		for _, stop := range []bool{false, true} {
			for n, seen := 1, true; seen; n++ {
				t.Run(fmt.Sprintf("move %v, stop %v, step %d", move, stop, n), func(t *testing.T) { seen = brokenOff(t, move, stop, n) })
			}
		}
	}
}

func TestTransferUndo(t *testing.T) {
	bin := ownTrash(t)
	tr, dir := tree(t)
	put(t, dir, "a", "a")
	put(t, dir, "d/b", "b")
	put(t, dir, "d/e/f", "f")
	put(t, dir, "to/x", "x")
	before := content(t, dir)
	_, out := carry(t, TransferOrder{From: dir, To: dir, Into: "to", Paths: []string{"a", "d"}})
	put(t, dir, "to/d/e/f", "changed")
	if got := back(tr, out.Change, false); got["to/a"] != nil || !errors.Is(got["to/d"], ErrSince) || out.Change.Done() {
		t.Error(got)
	}
	if get(t, dir, "to/d/b") != "b" || get(t, dir, "to/d/e/f") != "changed" {
		t.Error("the changed copy is touched")
	}
	if got := content(t, bin); !strings.Contains(got, "a=a") {
		t.Error("the copy is not in the trash:", got)
	}
	if err := os.RemoveAll(filepath.Join(dir, "to", "d")); err != nil {
		t.Fatal(err)
	}

	otherDisk(t)
	_, out = carry(t, TransferOrder{From: dir, To: dir, Into: "to", Paths: []string{"d"}, Move: true})
	out.all(t)
	if _, err := os.Lstat(filepath.Join(dir, "d")); err == nil {
		t.Error("the original is still there")
	}
	if got := back(tr, out.Change, false); got["to/d"] != nil || !out.Change.Done() {
		t.Error(got)
	}
	if after := content(t, dir); after != before {
		t.Errorf("%s\nwant\n%s", after, before)
	}
}

func TestTransferUndoOfWhatReplaced(t *testing.T) {
	ownTrash(t)
	tr, dir := tree(t)
	order := TransferOrder{From: dir, To: dir, Into: "to", Paths: []string{"a", "d"}, Taken: Replace, Asked: []string{"a", "d"}}
	for _, move := range []bool{false, true} {
		put(t, dir, "a", "new")
		put(t, dir, "d/b", "new")
		put(t, dir, "d/c", "c")
		put(t, dir, "to/a", "old")
		put(t, dir, "to/d/b", "old")
		put(t, dir, "to/d/kept", "kept")
		if err := os.MkdirAll(filepath.Join(dir, "d", "none"), 0o755); err != nil {
			t.Fatal(err)
		}
		order.Move = move
		_, out := carry(t, order)
		out.all(t)
		got := tr.Undo(context.Background(), out.Change, false)
		want := []Undone{{Path: "to/a", Replaced: true}, {Path: "to/d"}, {Path: "to/d/b", Replaced: true}}
		if move {
			want[0].To, want[1].To, want[2].To = "a", "d", "d/b"
		}
		if !slices.Equal(got, want) {
			t.Errorf("%+v, want %+v", got, want)
		}
		wantContent(t, dir, "a=new", "d", "d/b=new", "d/c=c", "d/none", "to", "to/d", "to/d/kept=kept")
	}
}

func TestTransferUndoWithoutATrash(t *testing.T) {
	bin := ownTrash(t)
	put(t, filepath.Dir(bin), filepath.Base(bin), "no folder")
	tr, dir := tree(t)
	put(t, dir, "d/a", "a")
	put(t, dir, "to/x", "x")
	_, out := carry(t, TransferOrder{From: dir, To: dir, Into: "to", Paths: []string{"d"}})
	if got := back(tr, out.Change, false); !errors.Is(got["to/d"], ErrNoTrash) || get(t, dir, "to/d/a") != "a" {
		t.Error(got)
	}
	put(t, dir, "to/d/a", "changed") // while the person thinks about it
	if got := back(tr, out.Change, true); !errors.Is(got["to/d"], ErrSince) || get(t, dir, "to/d/a") != "changed" {
		t.Error(got)
	}
	_, out = carry(t, TransferOrder{From: dir, To: dir, Into: "to", Paths: []string{"d/a"}})
	_ = back(tr, out.Change, false)
	if got := back(tr, out.Change, true); got["to/a"] != nil || !out.Change.Done() {
		t.Error(got)
	}
	wantContent(t, dir, "d", "d/a=a", "to", "to/d", "to/d/a=changed", "to/x=x")
}

// What was taken back is copied anew, not deleted.
func TestTransferRunsAgainAfterAnUndo(t *testing.T) {
	ownTrash(t)
	tr, dir := tree(t)
	put(t, dir, "d/a", "a")
	put(t, dir, "to/x", "x")
	job, err := NewTransfer(TransferOrder{From: dir, To: dir, Into: "to", Paths: []string{"d"}})
	if err != nil {
		t.Fatal(err)
	}
	setFault(t, func(step string) error {
		if step == "kit publish" {
			return errors.New("broken off")
		}
		return nil
	})
	out := again(t, job)
	setFault(t, func(string) error { return nil })
	if out.Entries[0].Done || len(out.Left) != 1 || out.Left[0].Path != "d/a" {
		t.Fatalf("%+v", out)
	}
	if got := back(tr, out.Change, false); got["to/d"] != nil {
		t.Error(got)
	}
	again(t, job).all(t)
	wantContent(t, dir, "d", "d/a=a", "to", "to/d", "to/d/a=a", "to/x=x")
}
