package files

import (
	"bytes"
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"

	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

type counted struct {
	fsys.File
	read, open *atomic.Int64
}

func (c counted) ReadAt(ctx context.Context, p []byte, off int64) (int, error) {
	n, err := c.File.ReadAt(ctx, p, off)
	c.read.Add(int64(n))
	return n, err
}

func (c counted) Close() error {
	c.open.Add(-1)
	return c.File.Close()
}

// counting counts what is read of archives and what stays open of them.
func counting(t *testing.T) (read, open *atomic.Int64) {
	t.Helper()
	read, open = new(atomic.Int64), new(atomic.Int64)
	was := archiveOpened
	archiveOpened = func(f fsys.File) fsys.File {
		open.Add(1)
		return counted{File: f, read: read, open: open}
	}
	t.Cleanup(func() { archiveOpened = was })
	return read, open
}

// noise does not get shorter when it is packed.
func noise(size int) string {
	data := make([]byte, size)
	_, _ = rand.NewChaCha8([32]byte{}).Read(data)
	return string(data)
}

func readInParts(t *testing.T, tree *Tree, name string, f Walked, want string, order func([]int64)) {
	t.Helper()
	const part = 256 << 10
	var offsets []int64
	for at := int64(0); at < f.Size; at += part {
		offsets = append(offsets, at)
	}
	order(offsets)
	for _, at := range offsets {
		size := int(min(part, f.Size-at))
		data, err := tree.ReadPart(name, f.Revision, at, size)
		if err != nil || !bytes.Equal(data, []byte(want[at:at+int64(size)])) {
			t.Fatal("part at", at, err)
		}
	}
}

func TestArchivePartsReadTheArchiveOnce(t *testing.T) {
	big := noise(heldAbove + 3<<20)
	dir := t.TempDir()
	packed := tarOf(t, true, member{name: "d/big", text: big})
	put(t, dir, "a.tar.gz", string(packed))
	tree := openTree(t, dir)
	read, open := counting(t)
	f := walked(t, tree, "a.tar.gz/d/big")[0]
	// Parts that travel side by side arrive a little out of order.
	readInParts(t, tree, "a.tar.gz/d/big", f, big, func(at []int64) {
		for i := 0; i+8 <= len(at); i += 8 {
			slices.Reverse(at[i : i+8])
		}
	})
	if got, most := read.Load(), int64(3*len(packed)); got > most {
		t.Errorf("%d bytes read of an archive of %d", got, len(packed))
	}
	if n := open.Load(); n != 0 {
		t.Error("open after the last part:", n)
	}
}

func TestArchivePartsCloseWhenIdleOrChanged(t *testing.T) {
	big := noise(heldAbove + 1<<20)
	dir := t.TempDir()
	put(t, dir, "a.tgz", string(tarOf(t, true, member{name: "big", text: big})))
	tree := openTree(t, dir)
	_, open := counting(t)
	was := heldIdle
	heldIdle = 0
	defer func() { heldIdle = was }()
	f := walked(t, tree, "a.tgz/big")[0]
	if _, err := tree.ReadPart("a.tgz/big", f.Revision, 0, 10); err != nil {
		t.Fatal(err)
	}
	testutil.WaitFor(t, time.Minute, "the idle entry to close", func() bool { return open.Load() == 0 })
	heldIdle = time.Hour
	if _, err := tree.ReadPart("a.tgz/big", f.Revision, 0, 10); err != nil {
		t.Fatal(err)
	}
	put(t, dir, "a.tgz", string(tarOf(t, true, member{name: "big", text: "new"})))
	if _, err := tree.ReadPart("a.tgz/big", f.Revision, 10, 10); !errors.Is(err, ErrChanged) {
		t.Error(err)
	}
	heldIdle = 0
	w, err := archiveWayOf(tree.dir)
	if err != nil {
		t.Fatal(err)
	}
	w.closeIdle()
	if n := open.Load(); n != 0 {
		t.Error("open:", n)
	}
}

func TestArchiveWalkFollowsAPackedTar(t *testing.T) {
	members := []member{{name: "d/z", text: noise(1 << 20)}, {name: "d/sub/"}, {name: "d/sub/y", text: noise(1 << 20)},
		{name: "d/a", text: noise(1 << 20)}, {name: "d/m", text: noise(1 << 20)}}
	dir := t.TempDir()
	packed := tarOf(t, true, members...)
	put(t, dir, "a.tar.gz", string(packed))
	tree := openTree(t, dir)
	all := walked(t, tree, "a.tar.gz/d")
	var order []string
	for _, e := range all {
		order = append(order, e.Path)
	}
	if !slices.Equal(order, []string{"", "z", "sub", "sub/y", "a", "m"}) {
		t.Fatal(order)
	}
	for _, from := range []string{"sub/y", "a"} {
		var rest []string
		_, err := tree.Walk(context.Background(), []string{"a.tar.gz/d"}, Place{Path: from}, func(e Walked) bool {
			rest = append(rest, e.Path)
			return true
		})
		if err != nil || !slices.Equal(rest, order[slices.Index(order, from):]) {
			t.Error(from, rest, err)
		}
	}
	read, _ := counting(t)
	for _, e := range all {
		if e.Kind == KindFile {
			if _, err := tree.ReadPart("a.tar.gz/d/"+e.Path, e.Revision, 0, int(e.Size)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if got := read.Load(); got > int64(2*len(packed)) {
		t.Errorf("%d bytes read of an archive of %d", got, len(packed))
	}
}
