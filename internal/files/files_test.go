package files

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func open(t *testing.T, dir string) *Tree {
	t.Helper()
	tree, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tree.Close() })
	return tree
}

func link(t *testing.T, target, name string) {
	t.Helper()
	if err := os.Symlink(target, name); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
}

func TestListLarge(t *testing.T) {
	dir := t.TempDir()
	for i := range 10_000 {
		write(t, filepath.Join(dir, fmt.Sprintf("f%05d", i)), nil)
	}
	write(t, filepath.Join(dir, "sub", ".hidden"), []byte("x"))
	entries, more, err := open(t, dir).List("")
	if err != nil || more || len(entries) != 10_001 {
		t.Fatalf("%d entries, more %v, %v", len(entries), more, err)
	}
	if entries[0].Name != "sub" || entries[0].Kind != KindDir || entries[1].Name != "f00000" {
		t.Errorf("order: %+v %+v", entries[0], entries[1])
	}
	sub, _, err := open(t, dir).List("sub")
	if err != nil || len(sub) != 1 || !sub[0].Hidden || sub[0].Size != 1 {
		t.Errorf("sub: %+v, %v", sub, err)
	}
}

func TestPathsStayInside(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "root")
	write(t, filepath.Join(base, "secret"), []byte("secret"))
	write(t, filepath.Join(dir, "in", "a"), []byte("a"))
	tree := open(t, dir)
	bad := []string{"..", "../secret", "in/../../secret", "/etc", "in//a", "./in", "a\x00b"}
	if runtime.GOOS == "windows" {
		bad = append(bad, `..\secret`, `C:\x`, "C:x", "NUL", "in/a:stream", "in./a")
	}
	for _, path := range bad {
		if _, err := tree.Read(path); !errors.Is(err, ErrOutside) {
			t.Errorf("Read(%q) = %v", path, err)
		}
	}
}

func TestLinksStayInside(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "root")
	write(t, filepath.Join(base, "secret"), []byte("secret"))
	write(t, filepath.Join(dir, "in", "a"), []byte("a"))
	tree := open(t, dir)
	link(t, base, filepath.Join(dir, "up"))
	link(t, filepath.Join("..", "secret"), filepath.Join(dir, "file"))
	link(t, "in", filepath.Join(dir, "good"))
	for _, path := range []string{"up/secret", "file"} {
		if c, err := tree.Read(path); err == nil {
			t.Errorf("Read(%q) gave %q", path, c.Text)
		}
	}
	if _, _, err := tree.List("up"); err == nil {
		t.Error("List leaves the folder")
	}
	if c, err := tree.Read("good/a"); err != nil || c.Text != "a" {
		t.Errorf("a link inside: %+v, %v", c, err)
	}
	checkLinks(t, tree)
	found, err := tree.Search(context.Background(), Query{Text: "secret", Content: true})
	if err != nil || len(found.Matches) != 0 {
		t.Errorf("search follows links: %+v, %v", found, err)
	}
}

// checkLinks expects three links, of which only the one inside opens.
func checkLinks(t *testing.T, tree *Tree) {
	t.Helper()
	entries, _, err := tree.List("")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, e := range entries {
		if e.Kind == KindLink {
			got[e.Name] = e.OpenDir && e.Target != ""
		}
	}
	if len(got) != 3 || !got["good"] || got["up"] || got["file"] {
		t.Errorf("links: %v", got)
	}
}

func utf16File(order binary.AppendByteOrder, text string) []byte {
	var out []byte
	for _, u := range utf16.Encode([]rune("\uFEFF" + text)) {
		out = order.AppendUint16(out, u)
	}
	return out
}

func TestRead(t *testing.T) {
	dir := t.TempDir()
	tree := open(t, dir)
	for name, tc := range map[string]struct {
		data     []byte
		status   Status
		encoding string
	}{
		"plain":   {[]byte("hé\n"), StatusText, "utf-8"},
		"bom":     {[]byte("\uFEFFhé\n"), StatusText, "utf-8-bom"},
		"le":      {utf16File(binary.LittleEndian, "hé\n"), StatusText, "utf-16le"},
		"be":      {utf16File(binary.BigEndian, "hé\n"), StatusText, "utf-16be"},
		"zero":    {[]byte("a\x00b"), StatusBinary, ""},
		"latin1":  {[]byte("h\xe9"), StatusBinary, ""},
		"big":     {make([]byte, MaxRead+1), StatusTooLarge, ""},
		"escaped": {[]byte(strings.Repeat("\x01", MaxRead)), StatusTooLarge, ""},
	} {
		write(t, filepath.Join(dir, name), tc.data)
		c, err := tree.Read(name)
		if err != nil || c.Status != tc.status || c.Encoding != tc.encoding || c.Revision == "" {
			t.Errorf("%s: %s %q %v", name, c.Status, c.Encoding, err)
		}
		if tc.status == StatusText && c.Text != "hé\n" {
			t.Errorf("%s: %q", name, c.Text)
		}
	}
	if _, err := tree.Read("none"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing file: %v", err)
	}
	if _, err := tree.Read(""); !errors.Is(err, ErrKind) {
		t.Errorf("a folder: %v", err)
	}
	// The same size within the same moment is another revision.
	before, _ := tree.Read("plain")
	write(t, filepath.Join(dir, "plain"), []byte("hè\n"))
	if after, _ := tree.Read("plain"); after.Revision == before.Revision {
		t.Error("a change kept the revision")
	}
}

func paths(f Found) (out []string) {
	for _, m := range f.Matches {
		p := m.Path
		if m.Line > 0 {
			p = fmt.Sprintf("%s:%d", p, m.Line)
		}
		out = append(out, p)
	}
	return out
}

func TestSearch(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "Note.txt"), []byte("one\nNeedle here\n"))
	write(t, filepath.Join(dir, ".git", "note"), []byte("needle"))
	write(t, filepath.Join(dir, "sub", "note.bin"), []byte("needle\x00"))
	write(t, filepath.Join(dir, "skipped", "note"), []byte("needle"))
	tree := open(t, dir)
	skip := func(rel string, _ bool) bool { return rel == "skipped" }
	run := func(q Query, ctx context.Context, end End, want ...string) {
		t.Helper()
		q.Skip = skip
		got, err := tree.Search(ctx, q)
		if err != nil || got.End != end || !slices.Equal(paths(got), want) {
			t.Errorf("%+v: %v %q %v", q, paths(got), got.End, err)
		}
	}
	all := context.Background()
	run(Query{Text: "note"}, all, EndDone, "Note.txt", "sub/note.bin")
	run(Query{Text: "Note"}, all, EndDone, "Note.txt")
	run(Query{Text: "needle", Content: true}, all, EndDone, "Note.txt:2")
	run(Query{Text: "note", Dir: "sub"}, all, EndDone, "sub/note.bin")
	run(Query{Text: "note", Matches: 1}, all, EndMatches, "Note.txt")
	run(Query{Text: "note", Visited: 2}, all, EndEntries, "Note.txt")
	late, stop := context.WithDeadline(all, time.Now().Add(-time.Second))
	defer stop()
	run(Query{Text: "note"}, late, EndTime)
	canceled, cancel := context.WithCancel(all)
	cancel()
	run(Query{Text: "note"}, canceled, EndCanceled)
}
