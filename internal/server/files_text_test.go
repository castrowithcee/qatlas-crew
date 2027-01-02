package server

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/files"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// readParts reads the rest of a text in parts of size bytes. each runs before every one of them.
func (c *testClient) readParts(first api.TextParts, size int, each func(at int)) (text string, changed bool) {
	c.t.Helper()
	all := append(make([]byte, 0, first.Bytes), first.Data...)
	for len(all) < first.Bytes {
		if each != nil {
			each(len(all))
		}
		var part api.FileTextPart
		c.must(api.MethodTextRead, api.FilesTextRead{FilesText: api.FilesText{Transfer: first.Transfer}, Offset: len(all), Size: size}, &part)
		all, changed = append(all, part.Data...), changed || part.Changed
	}
	return string(all), changed
}

// sendParts sends a text in parts of size bytes and returns its name. The last left bytes are kept back.
func (c *testClient) sendParts(p api.FilesTextSave, text string, size, left int) api.FilesText {
	c.t.Helper()
	p.Size = len(text)
	var out api.FileTextSaved
	c.must(api.MethodTextSave, p, &out)
	if out.Status != api.FileOpen || out.Transfer == 0 {
		c.t.Fatalf("%+v", out)
	}
	name := api.FilesText{Transfer: out.Transfer}
	for at := 0; at < len(text)-left; at += size {
		c.must(api.MethodTextWrite, api.FilesTextWrite{FilesText: name, Offset: at, Data: []byte(text[at:min(at+size, len(text)-left)])}, nil)
	}
	return name
}

func (c *testClient) openText(at api.FilesAt, first int) (out api.FileTextOpened) {
	c.t.Helper()
	c.must(api.MethodTextOpen, api.FilesTextOpen{FilesAt: at, First: first}, &out)
	return out
}

func fileText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// texts counts those that the server keeps.
func (s *testServer) texts() (n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.clients {
		c.texts.mu.Lock()
		n += len(c.texts.open)
		c.texts.mu.Unlock()
	}
	return n
}

// Parts end within characters and line breaks, and the file keeps its form.
func TestTextInParts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	at := api.FilesAt{Root: dir, Path: "a.txt"}
	s := startServer(t, newFake())
	c := s.connect()
	for name, f := range map[string]struct {
		raw, more string // more is what the file gets for an x at the end
		size      int
	}{
		"crlf and wide characters": {strings.Repeat("ä😀\r\n", 150_000), "x", 100_003},
		"utf-16":                   {"\xff\xfe" + strings.Repeat("\x22\x6f\r\x00\n\x00", 200_000), "x\x00", 100_003},
		"largest":                  {strings.Repeat("0123456\n", files.MaxText/8-1), "x", api.MaxTextPart},
	} {
		put(t, path, f.raw)
		opened := c.openText(at, 1001)
		text, changed := c.readParts(opened.TextParts, f.size, nil)
		if changed || opened.Status != api.FileText || len(opened.Data) != 1001 || opened.Stamp == "" || opened.Text != "" {
			t.Errorf("%s: %+v", name, opened.FileContent)
		}
		p := api.FilesTextSave{FilesAt: at, Revision: opened.Revision, Encoding: opened.Encoding, EOL: opened.EOL}
		var saved api.FileTextSaved
		c.must(api.MethodTextCommit, c.sendParts(p, text+"x", f.size, 0), &saved)
		if saved.Status != api.FileSaved || fileText(t, path) != f.raw+f.more {
			t.Errorf("%s: %+v, the file differs in more than the change", name, saved)
		}
		again := c.openText(at, api.MaxTextPart)
		if again.Revision != saved.Revision {
			t.Errorf("%s: revision %s, saved as %s", name, again.Revision, saved.Revision)
		}
		c.must(api.MethodTextClose, api.FilesText{Transfer: again.Transfer}, nil)
	}
	if n := s.texts(); n != 0 {
		t.Errorf("%d texts are left", n)
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Errorf("left behind: %v", left)
	}
}

func TestUnchangedText(t *testing.T) {
	dir := t.TempDir()
	at := api.FilesAt{Root: dir, Path: "a.txt"}
	c := startServer(t, newFake()).connect()
	for _, size := range []int{3, 2 * files.MaxRead} {
		put(t, filepath.Join(dir, "a.txt"), strings.Repeat("x", size))
		opened := c.openText(at, 1)
		var same, touched, other api.FileTextOpened
		known := api.FilesTextOpen{FilesAt: at, Revision: opened.Revision, Stamp: opened.Stamp}
		c.must(api.MethodTextOpen, known, &same)
		later := time.Now().Add(time.Minute)
		if err := os.Chtimes(filepath.Join(dir, "a.txt"), later, later); err != nil {
			t.Fatal(err)
		}
		c.must(api.MethodTextOpen, known, &touched)
		if !same.Unchanged || same.Stamp != opened.Stamp || !touched.Unchanged || size > 3 && touched.Stamp == opened.Stamp {
			t.Errorf("%+v %+v", same, touched)
		}
		put(t, filepath.Join(dir, "a.txt"), "y")
		c.must(api.MethodTextOpen, known, &other)
		if other.Unchanged || other.Revision == opened.Revision {
			t.Errorf("%+v", other)
		}
		c.must(api.MethodTextClose, api.FilesText{Transfer: opened.Transfer}, nil)
		c.must(api.MethodTextClose, api.FilesText{Transfer: other.Transfer}, nil)
	}
}

// The parts of a text are of one state of the file, whatever happens to that meanwhile.
func TestTextChangesWhileItIsReadInParts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	c := startServer(t, newFake()).connect()
	before := strings.Repeat("a", files.MaxRead)
	for name, change := range map[string]func(){
		"written": func() { put(t, path, strings.Repeat("b", files.MaxRead+1)) },
		"gone":    func() { _ = os.Remove(path) },
	} {
		put(t, path, before)
		opened := c.openText(api.FilesAt{Root: dir, Path: "a.txt"}, 10)
		text, changed := c.readParts(opened.TextParts, 300_000, func(at int) {
			if at == 300_010 {
				change()
			}
		})
		if !changed || text != before {
			t.Errorf("%s: changed %v, %d bytes of the old text", name, changed, strings.Count(text, "a"))
		}
	}
}

func TestTextSavedOverAnotherOne(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	at := api.FilesAt{Root: dir, Path: "a.txt"}
	s := startServer(t, newFake())
	c := s.connect()
	put(t, path, "old")
	p := api.FilesTextSave{FilesAt: at, Revision: c.openText(at, 9).Revision, Encoding: "utf-8"}
	mine := strings.Repeat("mine", 300_000)
	sent := c.sendParts(p, mine, 500_000, 0)
	put(t, path, "theirs")
	var late, early api.FileTextSaved
	c.must(api.MethodTextCommit, sent, &late)
	p.Size = len(mine)
	c.must(api.MethodTextSave, p, &early) // before anything is sent
	want := api.FileTextSaved{Root: dir, Status: api.FileChanged, Revision: c.openText(at, 9).Revision}
	if late != want || early != want {
		t.Errorf("%+v %+v", late, early)
	}
	if fileText(t, path) != "theirs" || s.texts() != 0 {
		t.Errorf("%q, %d texts left", fileText(t, path), s.texts())
	}
}

// What has not arrived as a whole never reaches the file, however it ends.
func TestTextGivenUp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	at := api.FilesAt{Root: dir, Path: "a.txt"}
	put(t, path, "old")
	s := startServer(t, newFake())
	c, other := s.connect(), s.connect()
	p := api.FilesTextSave{FilesAt: at, Revision: c.openText(at, 9).Revision, Encoding: "utf-8"}
	mine := strings.Repeat("mine", 300_000)
	misfit := func(offset int, data string) func(api.FilesText) {
		return func(name api.FilesText) {
			c.wantCode(api.CodeInvalid, api.MethodTextWrite, api.FilesTextWrite{FilesText: name, Offset: offset, Data: []byte(data)})
		}
	}
	for what, end := range map[string]func(name api.FilesText){
		"closed":            func(name api.FilesText) { c.must(api.MethodTextClose, name, nil) },
		"committed early":   func(name api.FilesText) { c.wantCode(api.CodeInvalid, api.MethodTextCommit, name) },
		"a gap":             misfit(len(mine)-2, "ab"),
		"twice":             misfit(0, "ab"),
		"before the start":  misfit(-1, "ab"),
		"more than was due": misfit(len(mine)-9, "0123456789"),
	} {
		name := c.sendParts(p, mine, 400_000, 9)
		other.wantCode(api.CodeInvalid, api.MethodTextCommit, name) // it is not theirs
		c.wantCode(api.CodeInvalid, api.MethodTextRead, api.FilesTextRead{FilesText: name, Size: 1})
		end(name)
		c.wantCode(api.CodeInvalid, api.MethodTextCommit, name)
		if fileText(t, path) != "old" || s.texts() != 0 {
			t.Errorf("%s: %q, %d texts left", what, fileText(t, path), s.texts())
		}
	}
	c.sendParts(p, mine, 400_000, 9)
	c.conn.Close()
	testutil.WaitFor(t, deadline, "the text to go with its connection", func() bool { return s.texts() == 0 })
	if left, _ := os.ReadDir(dir); fileText(t, path) != "old" || len(left) != 1 {
		t.Errorf("%q %v", fileText(t, path), left)
	}
}

func TestTextRefusesWhatIsTooMuch(t *testing.T) {
	dir := t.TempDir()
	at := api.FilesAt{Root: dir, Path: "a.txt"}
	put(t, filepath.Join(dir, "a.txt"), strings.Repeat("x", 100))
	s := startServer(t, newFake())
	c := s.connect()
	revision := c.openText(at, 100).Revision
	for _, p := range []api.FilesTextSave{
		{Size: -1}, {Size: files.MaxTextUTF8 + 1}, {Size: 3, Data: []byte("ab")}, {Size: 1, Data: []byte("ab")},
		{Size: api.MaxTextPart + 1, Data: make([]byte, api.MaxTextPart+1)}, {Size: 1, Data: []byte{0}}, {Size: 1, Data: []byte{0xff}},
	} {
		p.FilesAt, p.Revision, p.Encoding = at, revision, "utf-8"
		if err := c.call(api.MethodTextSave, p, nil); err == nil {
			t.Errorf("size %d with %d bytes was taken", p.Size, len(p.Data))
		}
	}
	for _, first := range []int{-1, api.MaxTextPart + 1} {
		c.wantCode(api.CodeInvalid, api.MethodTextOpen, api.FilesTextOpen{FilesAt: at, First: first})
	}
	c.wantCode(api.CodeInvalid, api.MethodTextOpen, api.FilesTextOpen{FilesAt: api.FilesAt{Root: dir, Path: "../a.txt"}})
	opened := c.openText(at, 1)
	for _, p := range []api.FilesTextRead{{Size: 0}, {Size: -1}, {Size: api.MaxTextPart + 1}, {Offset: -1, Size: 1}, {Offset: 101, Size: 1}} {
		p.Transfer = opened.Transfer
		if err := c.call(api.MethodTextRead, p, nil); err == nil {
			t.Errorf("%+v was taken", p)
		}
	}
	for range maxTexts - 1 {
		c.openText(at, 1)
	}
	c.wantCode(api.CodeInvalid, api.MethodTextOpen, api.FilesTextOpen{FilesAt: at})
	c.wantCode(api.CodeInvalid, api.MethodTextSave, api.FilesTextSave{FilesAt: at, Revision: revision, Encoding: "utf-8", Size: 5})
	s.connect().openText(at, 1) // others have room
	c.must(api.MethodTextClose, api.FilesText{Transfer: opened.Transfer}, nil)
	c.openText(at, 1)
}

// Nothing that is done with a text takes the lock that screens and keys need.
func TestTextsDoNotHoldUpTerminals(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	at := api.FilesAt{Root: dir, Path: "a.txt"}
	put(t, path, strings.Repeat("0123456\n", 5*files.MaxRead/8))
	fake := newFake()
	s := startSaved(t, fake, t.TempDir(), time.Hour)
	c, _ := s.attach(80, 24)
	pane := c.space(api.Launch{}).Pane
	term := fake.next(t)

	s.mu.Lock()
	opened := c.openText(at, api.MaxTextPart)
	text, _ := c.readParts(opened.TextParts, api.MaxTextPart, nil)
	p := api.FilesTextSave{FilesAt: at, Revision: opened.Revision, Encoding: opened.Encoding, EOL: opened.EOL}
	c.must(api.MethodDraftPatch, patchOf(at, text, "x"+text, opened.Revision), nil)
	var saved api.FileTextSaved
	c.must(api.MethodTextCommit, c.sendParts(p, text[1:], api.MaxTextPart, 0), &saved)
	s.mu.Unlock()
	if saved.Status != api.FileSaved {
		t.Errorf("%+v", saved)
	}

	// And between the parts a key gets to the program and its echo back, on the same connection.
	opened = c.openText(at, 1)
	keys := 0
	c.readParts(opened.TextParts, api.MaxTextPart, func(int) {
		if keys++; keys <= 5 {
			c.typeText(pane, "k")
			term.waitInput(t, strings.Repeat("k", keys))
			term.print(t, "k")
			c.waitScreen(pane, strings.Repeat("k", keys))
		}
	})
}

func BenchmarkTextOfTwentyMiB(b *testing.B) {
	raw := bytes.Repeat([]byte("a line of text of some length, 0123456789\n"), files.MaxText/42)
	dir := b.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), raw, 0o600); err != nil {
		b.Fatal(err)
	}
	c := &client{s: New(Options{Version: "test", StateDir: b.TempDir()}), done: make(chan struct{})}
	run := func(b *testing.B, res any, err error) any {
		b.Helper()
		if later, ok := res.(deferred); ok && err == nil {
			res, err = later()
		}
		if err != nil {
			b.Fatal(err)
		}
		return res
	}
	at := api.FilesAt{Root: dir, Path: "a.txt"}
	b.Run("read", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			res, err := c.textOpen(api.FilesTextOpen{FilesAt: at})
			opened := run(b, res, err).(api.FileTextOpened)
			for offset := 0; offset < opened.Bytes; offset += api.MaxTextPart {
				res, err = c.textRead(api.FilesTextRead{FilesText: api.FilesText{Transfer: opened.Transfer}, Offset: offset, Size: api.MaxTextPart})
				run(b, res, err)
			}
		}
	})
	b.Run("save", func(b *testing.B) {
		b.ReportAllocs()
		res, err := c.textOpen(api.FilesTextOpen{FilesAt: at})
		for revision := run(b, res, err).(api.FileTextOpened).Revision; b.Loop(); {
			raw[0] = 'a' + 'b' - raw[0]
			res, err := c.textSave(api.FilesTextSave{FilesAt: at, Revision: revision, Encoding: "utf-8", Size: len(raw)})
			name := api.FilesText{Transfer: run(b, res, err).(api.FileTextSaved).Transfer}
			for offset := 0; offset < len(raw); offset += api.MaxTextPart {
				res, err = c.textWrite(api.FilesTextWrite{FilesText: name, Offset: offset, Data: raw[offset:min(offset+api.MaxTextPart, len(raw))]})
				run(b, res, err)
			}
			res, err = c.textCommit(name)
			revision = run(b, res, err).(api.FileTextSaved).Revision
		}
	})
	b.Run("draft", func(b *testing.B) {
		b.ReportAllocs()
		for known := string(raw); b.Loop(); {
			text := known[:100] + "x" + known[101:]
			if text == known {
				text = known[:100] + "y" + known[101:]
			}
			res, err := c.draftPatch(patchOf(at, known, text, "r"))
			if run(b, res, err).(api.DraftPatched).Unknown {
				b.Fatal("the base is not known")
			}
			known = text
		}
	})
}
