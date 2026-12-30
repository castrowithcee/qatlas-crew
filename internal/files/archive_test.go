package files

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

type member struct {
	name, text, link string
	mode             int64
}

func zipOf(t *testing.T, members ...member) []byte {
	t.Helper()
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, m := range members {
		h := &zip.FileHeader{Name: m.name, Method: zip.Deflate, Modified: time.Unix(1700000000, 0)}
		text := m.text
		switch {
		case m.link != "":
			h.SetMode(fs.ModeSymlink | 0o777)
			text = m.link
		case m.mode != 0:
			h.SetMode(fs.FileMode(m.mode))
		}
		f, err := w.CreateHeader(h)
		if err == nil {
			_, err = f.Write([]byte(text))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func tarOf(t *testing.T, packed bool, members ...member) []byte {
	t.Helper()
	var out bytes.Buffer
	var z *gzip.Writer
	w := tar.NewWriter(&out)
	if packed {
		z = gzip.NewWriter(&out)
		w = tar.NewWriter(z)
	}
	for _, m := range members {
		h := &tar.Header{Name: m.name, Mode: 0o644, Size: int64(len(m.text)), Typeflag: tar.TypeReg,
			ModTime: time.Unix(1700000000, 0), Uid: 4242, Gid: 4242}
		if m.mode != 0 {
			h.Mode = m.mode
		}
		if m.link != "" {
			h.Typeflag, h.Linkname, h.Size = tar.TypeSymlink, m.link, 0
		}
		if strings.HasSuffix(m.name, "/") {
			h.Typeflag, h.Mode = tar.TypeDir, 0o755
		}
		if err := w.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(m.text)); err != nil && h.Size > 0 {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if z != nil {
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return out.Bytes()
}

func openTree(t *testing.T, dir string) *Tree {
	t.Helper()
	tree, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tree.Close() })
	return tree
}

func entryNames(entries []Entry) (out []string) {
	for _, e := range entries {
		out = append(out, e.Name)
	}
	return out
}

func TestArchiveFormats(t *testing.T) {
	members := []member{{name: "docs/deep/a.txt", text: "hello\n"}, {name: "b.txt", text: "b"}, {name: "empty"}}
	dir := t.TempDir()
	put(t, dir, "x.zip", string(zipOf(t, members...)))
	put(t, dir, "x.tar", string(tarOf(t, false, members...)))
	put(t, dir, "x.tar.gz", string(tarOf(t, true, members...)))
	put(t, dir, "X.TGZ", string(tarOf(t, true, members...)))
	tree := openTree(t, dir)
	top, _, err := tree.List("")
	if err != nil || len(top) != 4 {
		t.Fatal(top, err)
	}
	for _, e := range top {
		if !e.Archive || e.Kind != KindFile {
			t.Errorf("%+v is no archive", e)
		}
		list, more, err := tree.List(e.Name)
		if err != nil || more || !slices.Equal(entryNames(list), []string{"docs", "b.txt", "empty"}) {
			t.Fatal(e.Name, entryNames(list), err)
		}
		readsWithin(t, tree, e.Name)
	}
}

func readsWithin(t *testing.T, tree *Tree, name string) {
	t.Helper()
	deep, _, err := tree.List(name + "/docs/deep")
	if err != nil || len(deep) != 1 || deep[0].Size != 6 {
		t.Fatal(name, deep, err)
	}
	got, err := tree.Read(name + "/docs/deep/a.txt")
	if err != nil || got.Status != StatusText || got.Text != "hello\n" {
		t.Fatal(name, got, err)
	}
	if got, err := tree.Read(name + "/empty"); err != nil || got.Status != StatusText {
		t.Fatal(name, got, err)
	}
	stopsAtItsEdges(t, tree, name)
}

func stopsAtItsEdges(t *testing.T, tree *Tree, name string) {
	t.Helper()
	if raw, err := tree.Read(name); err != nil || raw.Status == "" {
		t.Fatal("the archive itself is a file", err)
	}
	if _, err := tree.Read(name + "/nothing"); !errors.Is(err, fs.ErrNotExist) {
		t.Error(name, err)
	}
	if _, _, err := tree.List(name + "/.."); err == nil {
		t.Error("\"..\" leads out of " + name)
	}
	if !tree.InArchive(name, true) || tree.InArchive(name, false) || !tree.InArchive(name+"/new", false) {
		t.Error("InArchive", name)
	}
}

func TestArchiveNames(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "folder.zip/inside", "x")
	put(t, dir, "plain.txt", "x")
	tree := openTree(t, dir)
	list, _, err := tree.List("folder.zip")
	if err != nil || !slices.Equal(entryNames(list), []string{"inside"}) || tree.InArchive("folder.zip/inside", false) {
		t.Fatal("a folder stays a folder", entryNames(list), err)
	}
	if _, _, err := tree.List("plain.txt"); !errors.Is(err, ErrKind) {
		t.Error(err)
	}
}

func TestArchiveLinksStayWithin(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "a.tar", string(tarOf(t, false, member{name: "../out", text: "x"}, member{name: "up", link: "../.."},
		member{name: "abs", link: "/etc"}, member{name: "d/f", text: "f"}, member{name: "in", link: "d"})))
	tree := openTree(t, dir)
	list, _, err := tree.List("a.tar")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range list {
		leads := e.Name == "up" || e.Name == "abs"
		if leads && e.OpenDir || e.Name == "in" && !e.OpenDir {
			t.Error("a link", e)
		}
		if _, _, err := tree.List("a.tar/" + e.Name); leads && err == nil {
			t.Error("listed through " + e.Name)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "out")); err == nil {
		t.Error("an entry came out")
	}
}

func TestLinkToAnArchive(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "a.tar", string(tarOf(t, false, member{name: "f", text: "f"})))
	if err := os.Symlink("a.tar", filepath.Join(dir, "link.tar")); err != nil {
		t.Skip("no right to make links")
	}
	tree := openTree(t, dir)
	list, _, err := tree.List("")
	i := slices.IndexFunc(list, func(e Entry) bool { return e.Name == "link.tar" })
	if err != nil || i < 0 || !list[i].Archive {
		t.Fatal(list, err)
	}
	if _, _, err := tree.List("link.tar"); err != nil {
		t.Error(err)
	}
}

func TestArchiveProblems(t *testing.T) {
	dir := t.TempDir()
	whole := zipOf(t, member{name: "a", text: "abc"})
	put(t, dir, "cut.zip", string(whole[:len(whole)/2]))
	put(t, dir, "junk.zip", "this is no archive")
	put(t, dir, "junk.tar.gz", "\x1f\x8bthis is no gzip stream")
	locked := bytes.Clone(whole)
	locked[6] |= 1                                           // local header
	locked[bytes.Index(locked, []byte("PK\x01\x02"))+8] |= 1 // directory
	put(t, dir, "locked.zip", string(locked))
	tree := openTree(t, dir)
	for _, name := range []string{"cut.zip", "junk.zip", "junk.tar.gz"} {
		if _, _, err := tree.List(name); !errors.Is(err, ErrArchiveDamaged) {
			t.Error(name, err)
		}
		if _, err := tree.Read(name + "/a"); !errors.Is(err, ErrArchiveDamaged) {
			t.Error(name, err)
		}
	}
	if list, _, err := tree.List("locked.zip"); err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	if _, err := tree.Read("locked.zip/a"); !errors.Is(err, ErrArchivePassword) {
		t.Error(err)
	}
}

func TestArchiveTooManyEntries(t *testing.T) {
	members := make([]member, 100_001)
	for i := range members {
		members[i].name = strconv.Itoa(i)
	}
	dir := t.TempDir()
	put(t, dir, "many.zip", string(zipOf(t, members...)))
	if _, _, err := openTree(t, dir).List("many.zip"); !errors.Is(err, ErrArchiveTooLarge) {
		t.Error(err)
	}
}

func walked(t *testing.T, tree *Tree, path string) (out []Walked) {
	t.Helper()
	if _, err := tree.Walk(context.Background(), []string{path}, Place{}, func(e Walked) bool {
		out = append(out, e)
		return true
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestArchiveWalkAndParts(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "a.tgz", string(tarOf(t, true, member{name: "d/f", text: "content", mode: 0o6777},
		member{name: "d/out", link: "../../x"}, member{name: "d/tricky", link: "f/../.."}, member{name: "d/ok", link: "f"})))
	tree := openTree(t, dir)
	all := walked(t, tree, "a.tgz/d")
	if len(all) != 5 || all[0].Kind != KindDir {
		t.Fatalf("%+v", all)
	}
	byPath := map[string]Walked{}
	for _, e := range all {
		byPath[e.Path] = e
	}
	if f := byPath["f"]; f.Mode&^0o755 != 0 || f.Size != 7 {
		t.Errorf("%+v", f)
	}
	for _, name := range []string{"out", "tricky"} {
		if e := byPath[name]; !errors.Is(e.Problem, ErrArchiveLink) || e.Target != "" {
			t.Errorf("%s: %+v", name, e)
		}
	}
	if e := byPath["ok"]; e.Kind != KindLink || e.Target != "f" {
		t.Errorf("%+v", e)
	}
	changesBetweenParts(t, tree, dir, byPath["f"])
}

func changesBetweenParts(t *testing.T, tree *Tree, dir string, f Walked) {
	t.Helper()
	data, err := tree.ReadPart("a.tgz/d/f", f.Revision, 2, 3)
	if err != nil || string(data) != "nte" {
		t.Fatal(string(data), err)
	}
	put(t, dir, "a.tgz", string(tarOf(t, true, member{name: "d/f", text: "other content"})))
	if _, err := tree.ReadPart("a.tgz/d/f", f.Revision, 0, 3); !errors.Is(err, ErrChanged) {
		t.Error(err)
	}
	if list, _, err := tree.List("a.tgz/d"); err != nil || len(list) != 1 || list[0].Size != 13 {
		t.Error("the changed archive is not read again", list, err)
	}
}

func transferred(t *testing.T, o TransferOrder) TransferResult {
	t.Helper()
	tr, err := NewTransfer(o)
	if err != nil {
		t.Fatal(err)
	}
	out, err := tr.Run(context.Background(), nil, func(TransferState) {})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestArchiveCopyOnThisMachine(t *testing.T) {
	for _, packed := range []bool{false, true} {
		dir := t.TempDir()
		name := "a.tar"
		if packed {
			name = "a.tar.gz"
		}
		put(t, dir, name, string(tarOf(t, packed, member{name: "d/run", text: "#!", mode: 0o7755},
			member{name: "d/deep/b", text: "b"}, member{name: "d/out", link: "../../x"})))
		put(t, dir, "to/keep", "k")
		out := transferred(t, TransferOrder{From: dir, To: dir, Into: "to", Paths: []string{name + "/d"}})
		for file, want := range map[string]string{"to/d/run": "#!", "to/d/deep/b": "b"} {
			if got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(file))); err != nil || string(got) != want {
				t.Fatal(packed, file, string(got), err, out.Left)
			}
		}
		info, err := os.Stat(filepath.Join(dir, "to", "d", "run"))
		if err != nil || info.Mode()&(fs.ModeSetuid|fs.ModeSetgid|fs.ModeSticky) != 0 {
			t.Error("special bits", info.Mode(), err)
		}
		if _, err := os.Lstat(filepath.Join(dir, "to", "d", "out")); err == nil {
			t.Error("a link that leads out was made")
		}
		if len(out.Left) != 1 || !errors.Is(out.Left[0].Err, ErrArchiveLink) {
			t.Errorf("%+v", out.Left)
		}
	}
}

func TestArchiveCopyRefusesAndLimits(t *testing.T) {
	dir := t.TempDir()
	whole := zipOf(t, member{name: "a", text: "abc"})
	locked := bytes.Clone(whole)
	locked[6] |= 1
	locked[bytes.Index(locked, []byte("PK\x01\x02"))+8] |= 1
	put(t, dir, "locked.zip", string(locked))
	put(t, dir, "ok.zip", string(whole))
	put(t, dir, "to/keep", "k")
	order := TransferOrder{From: dir, To: dir, Into: "to", Paths: []string{"locked.zip/a"}}
	out := transferred(t, order)
	if len(out.Left) != 1 || !errors.Is(out.Left[0].Err, ErrArchivePassword) {
		t.Errorf("%+v", out.Left)
	}
	if left, _ := os.ReadDir(filepath.Join(dir, "to")); len(left) != 1 {
		t.Error("something half is left", left)
	}
	order.Paths, order.Move = []string{"ok.zip/a"}, true
	if out := transferred(t, order); len(out.Left) != 1 || !errors.Is(out.Left[0].Err, ErrInArchive) {
		t.Errorf("%+v", out.Left)
	}
	was := maxUnpackedBytes
	maxUnpackedBytes = 2
	defer func() { maxUnpackedBytes = was }()
	order.Move = false
	if out := transferred(t, order); len(out.Left) != 1 || !errors.Is(out.Left[0].Err, ErrArchiveTooLarge) {
		t.Errorf("%+v", out.Left)
	}
	all := walked(t, openTree(t, dir), "ok.zip/a")
	if len(all) != 1 || !errors.Is(all[0].Problem, ErrArchiveTooLarge) {
		t.Errorf("%+v", all)
	}
}
