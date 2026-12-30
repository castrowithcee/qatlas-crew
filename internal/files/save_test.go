package files

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"
)

func tree(t *testing.T) (*Tree, string) {
	t.Helper()
	dir := t.TempDir()
	tr, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	return tr, dir
}

func put(t *testing.T, dir, name, text string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func get(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func names(t *testing.T, dir string) (out []string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func symlink(t *testing.T, target, name string) {
	t.Helper()
	if err := os.Symlink(target, name); err != nil {
		t.Skip("cannot make a link: ", err)
	}
}

// editOf is what a client sends back after reading the file.
func editOf(t *testing.T, tr *Tree, name string) Edit {
	t.Helper()
	c, err := tr.Read(name)
	if err != nil || c.Status != StatusText {
		t.Fatalf("read: %+v, %v", c, err)
	}
	return Edit{Text: c.Text, Encoding: c.Encoding, EOL: c.EOL, Revision: c.Revision}
}

func TestSaveKeepsEncodingAndLineEndings(t *testing.T) {
	forms := map[string]string{
		"utf-8": "a\nb\n", "utf-8 crlf": "a\r\nb\r\n", "mixed": "a\r\nb\nc\rd", "no break": "a", "odd": "a\r\r\nb",
		"empty": "", "bom": "\xef\xbb\xbfa\r\nb", "two boms": "\xef\xbb\xbf\xef\xbb\xbfa",
		"utf-16le": string(encodeUTF16(binary.LittleEndian, "ä 😀\r\nb")),
		"utf-16be": string(encodeUTF16(binary.BigEndian, "ä\nb\n")),
	}
	for label, raw := range forms {
		tr, dir := tree(t)
		put(t, dir, "f", raw)
		e := editOf(t, tr, "f")
		got, err := tr.Save("f", e)
		if err != nil || got.Changed || got.Revision != e.Revision || get(t, dir, "f") != raw {
			t.Errorf("%s: unchanged save: %+v %v %q", label, got, err, get(t, dir, "f"))
		}
		// A real change keeps the form: what is read again is what was saved.
		e.Text += "x"
		if got, err = tr.Save("f", e); err != nil || got.Changed {
			t.Fatalf("%s: %+v %v", label, got, err)
		}
		if now := editOf(t, tr, "f"); now.Text != e.Text || now.Encoding != e.Encoding || now.Revision != got.Revision {
			t.Errorf("%s: read back %+v, saved %+v", label, now, e)
		}
	}
}

func TestSaveSetsLineEndings(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "f", "a\r\nb\r\n")
	e := editOf(t, tr, "f")
	e.Text = "a\nc\r\nb\n" // as an editor that knows only line feeds gives it
	if _, err := tr.Save("f", e); err != nil || get(t, dir, "f") != "a\r\nc\r\nb\r\n" {
		t.Errorf("%v %q", err, get(t, dir, "f"))
	}
}

func TestSaveRefusesText(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "f", "a")
	rev := editOf(t, tr, "f").Revision
	big := string(make([]byte, MaxRead+1))
	for _, e := range []Edit{
		{Text: "a\x00", Encoding: "utf-8"}, {Text: "\xff", Encoding: "utf-8"}, {Text: "a", Encoding: "latin1"},
		{Text: "a", Encoding: "utf-8", EOL: "cr"}, {Text: big, Encoding: "utf-8"},
	} {
		e.Revision = rev
		if _, err := tr.Save("f", e); err == nil {
			t.Errorf("%q %s %s was taken", e.Text[:1], e.Encoding, e.EOL)
		}
	}
	put(t, dir, "surrogate", "\xff\xfe\x00\xd8")
	if c, err := tr.Read("surrogate"); err != nil || c.Status != StatusBinary {
		t.Errorf("lone surrogate: %+v %v", c, err)
	}
}

func TestSaveChangedMeanwhile(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "f", "old")
	e := editOf(t, tr, "f")
	e.Text = "mine"
	put(t, dir, "f", "theirs")
	got, err := tr.Save("f", e)
	if err != nil || !got.Changed || got.Revision != hashOf([]byte("theirs")) || get(t, dir, "f") != "theirs" {
		t.Fatalf("%+v %v", got, err)
	}
	e.Revision = got.Revision // overwriting names what it replaces
	if got, err = tr.Save("f", e); err != nil || got.Changed || get(t, dir, "f") != "mine" {
		t.Fatalf("%+v %v", got, err)
	}
	if err := os.Remove(filepath.Join(dir, "f")); err != nil {
		t.Fatal(err)
	}
	if got, err = tr.Save("f", e); err != nil || !got.Changed || got.Revision != "" || len(names(t, dir)) != 0 {
		t.Fatalf("gone: %+v %v", got, err)
	}
}

func setFault(t *testing.T, fn func(step string) error) {
	t.Helper()
	var one sync.Mutex // the kit works on several entries at once
	fault = func(step string) error {
		one.Lock()
		defer one.Unlock()
		return fn(step)
	}
	t.Cleanup(func() { fault = func(string) error { return nil } })
}

func TestSaveBrokenOffAtEveryStep(t *testing.T) {
	broken := errors.New("broken off")
	for _, step := range []string{"create", "chown", "attributes", "write", "chmod", "sync", "close", "check", "rename"} {
		tr, dir := tree(t)
		put(t, dir, "f", "old")
		e := editOf(t, tr, "f")
		e.Text = "new"
		setFault(t, func(s string) error {
			if s == step {
				return broken
			}
			return nil
		})
		if _, err := tr.Save("f", e); !errors.Is(err, broken) {
			t.Errorf("%s: %v", step, err)
		}
		if got := names(t, dir); get(t, dir, "f") != "old" || !slices.Equal(got, []string{"f"}) {
			t.Errorf("%s: %q, %v", step, get(t, dir, "f"), got)
		}
	}
}

func TestSaveChecksAgainBeforeTheRename(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "f", "old")
	e := editOf(t, tr, "f")
	e.Text = "mine"
	setFault(t, func(step string) error {
		if step == "check" {
			put(t, dir, "f", "theirs")
		}
		return nil
	})
	got, err := tr.Save("f", e)
	if err != nil || !got.Changed || get(t, dir, "f") != "theirs" || len(names(t, dir)) != 1 {
		t.Fatalf("%+v %v %v", got, err, names(t, dir))
	}
}

func TestSaveAtOnce(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "f", "old")
	e := editOf(t, tr, "f")
	var wg sync.WaitGroup
	got := make([]Saved, 8)
	for i := range got {
		wg.Add(1)
		go func() {
			defer wg.Done()
			one := e
			one.Text = string(rune('a' + i))
			var err error
			if got[i], err = tr.Save("f", one); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	saved := 0
	for i, s := range got {
		if !s.Changed {
			saved++
			if get(t, dir, "f") != string(rune('a'+i)) {
				t.Error("the winner is not in the file")
			}
		}
	}
	if saved != 1 {
		t.Errorf("%d saves of one revision", saved)
	}
}

func TestSaveKeepsRights(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "run", "old")
	if runtime.GOOS != "windows" {
		if err := os.Chmod(filepath.Join(dir, "run"), 0o751); err != nil {
			t.Fatal(err)
		}
	}
	e := editOf(t, tr, "run")
	e.Text = "new"
	before, err := os.Stat(filepath.Join(dir, "run"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tr.Save("run", e); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(filepath.Join(dir, "run"))
	if err != nil || after.Mode() != before.Mode() {
		t.Errorf("mode %v, was %v, %v", after.Mode(), before.Mode(), err)
	}
}

func TestSaveRefusesReadOnlyAndHardLinks(t *testing.T) {
	tr, dir := tree(t)
	put(t, dir, "ro", "old")
	put(t, dir, "two", "old")
	if err := os.Chmod(filepath.Join(dir, "ro"), 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(dir, "ro"), 0o644) })
	e := editOf(t, tr, "ro")
	e.Text = "new"
	if _, err := tr.Save("ro", e); !errors.Is(err, ErrReadOnly) || get(t, dir, "ro") != "old" {
		t.Errorf("read-only: %v", err)
	}
	if err := os.Link(filepath.Join(dir, "two"), filepath.Join(dir, "other")); err != nil {
		t.Skip("no hard links: ", err)
	}
	e = editOf(t, tr, "two")
	e.Text = "new"
	if _, err := tr.Save("two", e); !errors.Is(err, ErrHardLinked) || get(t, dir, "two") != "old" {
		t.Errorf("hard link: %v", err)
	}
}

func TestSaveThroughALink(t *testing.T) {
	tr, dir := tree(t)
	out := t.TempDir()
	put(t, out, "secret", "old")
	put(t, dir, "real/f", "old")
	symlink(t, filepath.Join("real", "f"), filepath.Join(dir, "in"))
	symlink(t, "real", filepath.Join(dir, "folder"))
	symlink(t, filepath.Join(out, "secret"), filepath.Join(dir, "out"))
	symlink(t, filepath.Join("..", filepath.Base(out), "secret"), filepath.Join(dir, "up"))
	for _, name := range []string{"in", "folder/f"} {
		e := editOf(t, tr, name)
		e.Text += " " + name
		if _, err := tr.Save(name, e); err != nil {
			t.Fatal(err)
		}
	}
	if info, err := os.Lstat(filepath.Join(dir, "in")); err != nil || info.Mode().IsRegular() {
		t.Error("the link is gone", err)
	}
	if got := get(t, dir, "real/f"); got != "old in folder/f" {
		t.Errorf("%q", got)
	}
	for _, name := range []string{"out", "up"} {
		_, err := tr.Save(name, Edit{Text: "new", Encoding: "utf-8", Revision: hashOf([]byte("old"))})
		if !errors.Is(err, ErrOutside) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if get(t, out, "secret") != "old" {
		t.Error("written outside")
	}
}
