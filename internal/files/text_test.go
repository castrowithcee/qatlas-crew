package files

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// textEdit is what a client sends back after reading the file with ReadText.
func textEdit(t *testing.T, tr *Tree, name string) Edit {
	t.Helper()
	c, err := tr.ReadText(name)
	if err != nil || c.Status != StatusText {
		t.Fatalf("read: %s %d, %v", c.Status, c.Size, err)
	}
	return Edit{Text: c.Text, Encoding: c.Encoding, EOL: c.EOL, Revision: c.Revision}
}

func TestLargeTextsStayAsTheyAre(t *testing.T) {
	const line = "a line of text, ä 😀"
	long := strings.Repeat("no line break ", MaxText/14)
	forms := map[string]string{
		"just below":     strings.Repeat("x\n", MaxText/2),
		"one long line":  long,
		"lf":             strings.Repeat(line+"\n", 100_000),
		"crlf":           strings.Repeat(line+"\r\n", 100_000),
		"mixed":          strings.Repeat(line+"\r\n"+line+"\n", 50_000),
		"with a mark":    "\xef\xbb\xbf" + strings.Repeat(line+"\r\n", 100_000),
		"utf-16le":       string(encodeUTF16(binary.LittleEndian, strings.Repeat(line+"\r\n", 200_000))),
		"utf-16be":       string(encodeUTF16(binary.BigEndian, "ab"+strings.Repeat("漢字\n", MaxText/2/3-1))),
		"control":        strings.Repeat("\x01", 2*MaxRead), // six times as long in JSON
		"small":          "abc\r\nd",
		"over the other": strings.Repeat("y", MaxRead+1),
	}
	for label, raw := range forms {
		tr, dir := tree(t)
		put(t, dir, "f", raw)
		e := textEdit(t, tr, "f")
		if got, err := tr.SaveText("f", e); err != nil || got.Changed || got.Revision != e.Revision {
			t.Errorf("%s: unchanged save: %+v %v", label, got, err)
		}
		if label == "just below" {
			e.Text = e.Text[2:] + "\n"
			raw = raw[2:] + "\n"
		} else {
			e.Text = e.Text[:1] + e.Text[2:]
			raw = strings.Replace(raw, cut(raw), "", 1)
		}
		got, err := tr.SaveText("f", e)
		if err != nil || got.Changed || got.Revision != hashOf([]byte(raw)) || get(t, dir, "f") != raw {
			t.Errorf("%s: %+v %v, the file differs in more than the change", label, got, err)
		}
		if left := names(t, dir); len(left) != 1 {
			t.Errorf("%s: left behind %v", label, left)
		}
	}
}

// cut is the second character of a file, which is one of ASCII here, or the second unit of UTF-16.
func cut(raw string) string {
	switch {
	case strings.HasPrefix(raw, "\xff\xfe"), strings.HasPrefix(raw, "\xfe\xff"):
		return raw[4:6]
	case strings.HasPrefix(raw, "\xef\xbb\xbf"):
		return raw[4:5]
	}
	return raw[1:2]
}

func TestTextLimits(t *testing.T) {
	tr, dir := tree(t)
	for _, c := range []struct {
		size       int
		read, text Status
	}{
		{MaxRead, StatusText, StatusText}, {MaxRead + 1, StatusTooLarge, StatusText},
		{5<<20 - 1, StatusTooLarge, StatusText}, {5<<20 + 1, StatusTooLarge, StatusText},
		{MaxText, StatusTooLarge, StatusText}, {MaxText + 1, StatusTooLarge, StatusTooLarge},
	} {
		put(t, dir, "f", strings.Repeat("x", c.size))
		old, err := tr.Read("f")
		now, err2 := tr.ReadText("f")
		if err != nil || err2 != nil || old.Status != c.read || now.Status != c.text || now.Size != int64(c.size) || old.Size != now.Size {
			t.Errorf("%d bytes: %s and %s, %v %v", c.size, old.Status, now.Status, err, err2)
		}
		if c.size == MaxRead && old.Revision != now.Revision {
			t.Error("the revisions of a small file differ")
		}
	}
	put(t, dir, "bin", "\x00"+strings.Repeat("x", 2*MaxRead))
	if c, err := tr.ReadText("bin"); err != nil || c.Status != StatusBinary {
		t.Error(c.Status, err)
	}
}

func TestSaveTextLimit(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "f", "old")
	e := textEdit(t, tr, "f")
	e.Text = strings.Repeat("x", MaxText+1)
	if _, err := tr.SaveText("f", e); !errors.Is(err, ErrTooLarge) || get(t, dir, "f") != "old" {
		t.Error(err)
	}
	e.Text = strings.Repeat("x", MaxRead+1)
	if _, err := tr.Save("f", e); !errors.Is(err, ErrTooLarge) || get(t, dir, "f") != "old" {
		t.Error("the old limit does not hold any more:", err)
	}
}

// What is written to while it is read is neither the one content nor the other.
func TestTextWrittenToWhileItIsRead(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "f", strings.Repeat("a", 2*MaxRead))
	e := textEdit(t, tr, "f")
	write := func(step string) error {
		if step != "read text" {
			return nil
		}
		f, err := os.OpenFile(filepath.Join(dir, "f"), os.O_WRONLY|os.O_APPEND, 0)
		if err == nil {
			_, err = f.WriteString("b")
			_ = f.Close()
		}
		return err
	}
	setFault(t, write)
	if c, err := tr.ReadText("f"); !errors.Is(err, ErrChanged) || c.Text != "" {
		t.Errorf("%v with %d bytes", err, len(c.Text))
	}
	e.Text = "mine"
	before := get(t, dir, "f")
	if got, err := tr.SaveText("f", e); err != nil || !got.Changed || !strings.HasPrefix(get(t, dir, "f"), before) {
		t.Errorf("%+v %v", got, err)
	}
}

func TestSaveTextChecksAgainBeforeTheRename(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "f", strings.Repeat("a", 2*MaxRead))
	e := textEdit(t, tr, "f")
	theirs := strings.Repeat("b", 2*MaxRead)
	setFault(t, func(step string) error {
		if step == "check" {
			put(t, dir, "f", theirs)
		}
		return nil
	})
	e.Text = "mine"
	got, err := tr.SaveText("f", e)
	if err != nil || !got.Changed || got.Revision != hashOf([]byte(theirs)) || get(t, dir, "f") != theirs || len(names(t, dir)) != 1 {
		t.Errorf("%+v %v %v", got, err, names(t, dir))
	}
}

func TestSavable(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "f", "old")
	rev := textEdit(t, tr, "f").Revision
	if got, err := tr.Savable("f", rev); err != nil || got.Changed {
		t.Errorf("%+v %v", got, err)
	}
	if got, err := tr.Savable("f", "other"); err != nil || !got.Changed || got.Revision != rev {
		t.Errorf("%+v %v", got, err)
	}
	if got, err := tr.Savable("none", rev); err != nil || !got.Changed || got.Revision != "" {
		t.Errorf("%+v %v", got, err)
	}
	if err := os.Chmod(filepath.Join(dir, "f"), 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(dir, "f"), 0o644) })
	if _, err := tr.Savable("f", rev); !errors.Is(err, ErrReadOnly) {
		t.Error(err)
	}
}

func TestStampFollowsTheFile(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "sub/f", "old")
	symlink(t, filepath.Join("sub", "f"), filepath.Join(dir, "link"))
	c, err := tr.ReadText("link")
	if err != nil {
		t.Fatal(err)
	}
	if now, err := tr.Stamp("link"); err != nil || now != c.Stamp() {
		t.Errorf("%q, want %q, %v", now, c.Stamp(), err)
	}
	later := c.Modified.Add(time.Second)
	if err := os.Chtimes(filepath.Join(dir, "sub", "f"), later, later); err != nil {
		t.Fatal(err)
	}
	if now, err := tr.Stamp("link"); err != nil || now == c.Stamp() {
		t.Errorf("%q, %v", now, err)
	}
	if _, err := tr.Stamp("../x"); !errors.Is(err, ErrOutside) {
		t.Error(err)
	}
}

// Files that the system makes up have no size.
func TestTextWithoutASize(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("no /proc")
	}
	tr, err := Open("/proc/self")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tr.Close() }()
	if c, err := tr.ReadText("status"); err != nil || c.Status != StatusText || c.Text == "" {
		t.Errorf("%s %q %v", c.Status, c.Text, err)
	}
}

// Searching and archives keep the limit they always had.
func TestSearchReadsNoLargeTexts(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "most", "needle"+strings.Repeat("x", MaxRead-6))
	put(t, dir, "more", "needle"+strings.Repeat("x", MaxRead-5))
	found, err := tr.Search(t.Context(), Query{Text: "needle", Content: true})
	if err != nil || len(found.Matches) != 1 || found.Matches[0].Path != "most" {
		t.Errorf("%+v %v", found, err)
	}
}

func TestArchivesGiveNoLargeTexts(t *testing.T) {
	_, dir := tree(t)
	put(t, dir, "a.zip", string(zipOf(t, member{name: "most", text: strings.Repeat("x", MaxRead)},
		member{name: "more", text: strings.Repeat("x", MaxRead+1)})))
	tr := openTree(t, dir)
	most, err := tr.ReadText("a.zip/most")
	more, err2 := tr.ReadText("a.zip/more")
	if err != nil || err2 != nil || most.Status != StatusText || more.Status != StatusTooLarge || more.Size != MaxRead+1 {
		t.Errorf("%s and %s, %v %v", most.Status, more.Status, err, err2)
	}
}

func BenchmarkLargeText(b *testing.B) {
	for name, raw := range map[string]string{
		"utf-8":  strings.Repeat("a line of text of some length, ä\n", MaxText/35),
		"utf-16": string(encodeUTF16(binary.LittleEndian, strings.Repeat("a line of text\r\n", MaxText/33))),
	} {
		dir := b.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "f"), []byte(raw), 0o600); err != nil {
			b.Fatal(err)
		}
		tr, err := Open(dir)
		if err != nil {
			b.Fatal(err)
		}
		b.Cleanup(func() { _ = tr.Close() })
		b.Run(name+"/read", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := tr.ReadText("f"); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(name+"/save", func(b *testing.B) {
			b.ReportAllocs()
			c, err := tr.ReadText("f")
			if err != nil {
				b.Fatal(err)
			}
			e := Edit{Text: c.Text, Encoding: c.Encoding, EOL: c.EOL, Revision: c.Revision}
			for b.Loop() {
				e.Text += "x"
				saved, err := tr.SaveText("f", e)
				if err != nil || saved.Changed {
					b.Fatal(saved, err)
				}
				e.Revision = saved.Revision
			}
		})
	}
}
