package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/texts"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/server"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// editor is a client with a terminal that reads and saves texts on the same connection.
type editor struct {
	t     *testing.T
	c     *client.Client
	x     *texts.Texts
	typed int // keys whose echo has come
}

func editorAt(t *testing.T, s *station, caps ...string) *editor {
	t.Helper()
	c, err := client.Attach(s.connect(caps...), api.Size{Cols: 80, Rows: 24}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	e := &editor{t: t, c: c, x: texts.New(c)}
	testutil.WaitFor(t, deadline, "a pane", func() bool { _ = c.Sync(); return c.Focused() != "" && c.Screen(c.Focused()) != nil })
	return e
}

func (e *editor) echoed() (n int) {
	if s := e.c.Screen(e.c.Focused()); s != nil {
		for _, cell := range s.Cells {
			n += strings.Count(cell.Text, "k")
		}
	}
	return n
}

// while runs fn as the interface does, in another goroutine, and types one key after the other until it is done. It
// returns how many keys came back meanwhile.
func (e *editor) while(fn func()) (keys int) {
	e.t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); fn() }()
	before, waiting := e.typed, false
	limit := time.After(deadline)
	for {
		if !waiting && e.typed < 1500 { // what fits the screen
			e.c.Send(api.MethodPaneInput, api.PaneInput{Pane: e.c.Focused(), Data: []byte("k")})
			waiting = true
		}
		select {
		case <-e.c.Wake():
			if e.c.Sync() != nil {
				<-done
				return e.typed - before
			}
			if e.echoed() > e.typed {
				e.typed, waiting = e.typed+1, false
			}
		case <-done:
			if waiting {
				testutil.WaitFor(e.t, deadline, "the last echo", func() bool { _ = e.c.Sync(); return e.echoed() > e.typed })
				e.typed++
			}
			return e.typed - before
		case <-limit:
			e.t.Fatal("it does not end")
		}
	}
}

func (e *editor) read(at api.FilesAt, progress texts.Progress) (f texts.File) {
	e.t.Helper()
	e.while(func() {
		var err error
		if f, err = e.x.Read(e.t.Context(), api.FilesTextOpen{FilesAt: at}, progress); err != nil {
			e.t.Error(err)
		}
	})
	return f
}

func textOf(at api.FilesAt, f texts.File, text string) texts.Text {
	return texts.Text{FilesAt: at, Text: text, Revision: f.Revision, Encoding: f.Encoding, EOL: f.EOL}
}

// A file of 20 MiB is read, changed and saved over a line to another machine, while the terminal goes on.
func TestEditALargeText(t *testing.T) {
	s := newStation(t, time.Millisecond)
	dir := t.TempDir()
	at := api.FilesAt{Root: dir, Path: "a.txt"}
	raw := bytes.Repeat([]byte("ä line of text\r\n"), texts.MaxText/17-1)
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	e := editorAt(t, s, clientCapabilities...)
	var f texts.File
	var err error
	began := time.Now()
	reading := e.while(func() { f, err = e.x.Read(t.Context(), api.FilesTextOpen{FilesAt: at}, nil) })
	if err != nil || f.Text != string(raw) || f.EOL != api.EOLCRLF {
		t.Fatalf("%d bytes, %v", len(f.Text), err)
	}
	half := time.Since(began)
	middle := bytes.IndexByte(raw[len(raw)/2:], 'l') + len(raw)/2
	text := f.Text[:middle] + "changed " + f.Text[middle:]
	var saved api.FileWritten
	saving := e.while(func() { saved, err = e.x.Save(t.Context(), textOf(at, f, text), nil) })
	if err != nil || saved.Status != api.FileSaved {
		t.Fatalf("%+v %v", saved, err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(got) != text {
		t.Error("the file differs in more than the change")
	}
	t.Logf("read in %v with %d keys, saved in %v with %d keys", half, reading, time.Since(began)-half, saving)
	if reading < 3 || saving < 3 {
		t.Errorf("the terminal stood still: %d and %d keys", reading, saving)
	}
}

// While the file is written to, the text that comes is that of one state of it.
func TestLargeTextChangesWhileItIsRead(t *testing.T) {
	s := newStation(t, 0)
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	content := func(letter string) string { return strings.Repeat(letter, 3<<20) }
	if err := os.WriteFile(path, []byte(content("a")), 0o600); err != nil {
		t.Fatal(err)
	}
	e, once := editorAt(t, s, clientCapabilities...), false
	f := e.read(api.FilesAt{Root: dir, Path: "a.txt"}, func(done, _ int) {
		if done > 1<<20 && !once {
			once = true
			if err := os.WriteFile(path, []byte(content("b")+"c"), 0o600); err != nil {
				t.Error(err)
			}
		}
	})
	if f.Text != content("b")+"c" {
		t.Errorf("%d a and %d b", strings.Count(f.Text, "a"), strings.Count(f.Text, "b"))
	}
}

// Whatever breaks a save off, the file has its old content and nothing lies beside it.
func TestSavingALargeTextBreaksOff(t *testing.T) {
	s := newStation(t, 0)
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	at := api.FilesAt{Root: dir, Path: "a.txt"}
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := func(why string) {
		t.Helper()
		got, _ := os.ReadFile(path)
		if left, _ := os.ReadDir(dir); string(got) != "old" || len(left) != 1 {
			t.Errorf("%s: %.20q, %v", why, got, left)
		}
	}
	large := strings.Repeat("new\n", 1<<20)
	e := editorAt(t, s, clientCapabilities...)
	f := e.read(at, nil)
	for range 6 { // none of them leaves anything that is in the way of the next
		ctx, cancel := context.WithCancel(t.Context())
		var err error
		e.while(func() {
			_, err = e.x.Save(ctx, textOf(at, f, large), func(done, _ int) {
				if done > 1<<20 {
					cancel()
				}
			})
		})
		if !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
		old("canceled")
	}

	s.cut.Store(3 << 20)
	broken := editorAt(t, s, clientCapabilities...)
	var err error
	broken.while(func() { _, err = broken.x.Save(t.Context(), textOf(at, f, large), nil) })
	if !errors.Is(err, client.ErrClosed) {
		t.Error(err)
	}
	old("the line broke")

	var saved api.FileWritten
	e.while(func() { saved, err = e.x.Save(t.Context(), textOf(at, f, large), nil) })
	if got, _ := os.ReadFile(path); err != nil || saved.Status != api.FileSaved || string(got) != large {
		t.Errorf("%+v %v, %d bytes", saved, err, len(got))
	}
}

func TestLargeDraftComesBack(t *testing.T) {
	state := t.TempDir()
	s := newStation(t, 0, func(o *server.Options) { o.StateDir, o.CacheDir = state, filepath.Join(state, "cache") })
	dir := t.TempDir()
	at := api.FilesAt{Root: dir, Path: "a.txt"}
	raw := strings.Repeat("ä line\n", 1<<19)
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	e := editorAt(t, s, clientCapabilities...)
	f := e.read(at, nil)
	text := "first " + f.Text + "last"
	sent := 0
	e.while(func() {
		for _, step := range [][2]string{{text, f.Text}, {text + "!", text}, {text + "?", "what the server lacks"}} {
			if got, err := e.x.WriteDraft(t.Context(), textOf(at, f, step[0]), step[1], func(done, _ int) { sent = done }); err != nil || !got.Available {
				t.Errorf("%+v %v", got, err)
			}
			if all := step[0] == text+"?"; (sent > 0) != all {
				t.Errorf("%d bytes were sent", sent)
			}
		}
	})
	other := editorAt(t, s, clientCapabilities...)
	other.while(func() {
		has, err := other.x.HasDraft(t.Context(), at)
		got, err2 := other.x.ReadDraft(t.Context(), at, nil)
		if !has || !got.Found || got.Text != text+"?" || got.Revision != f.Revision || err != nil || err2 != nil {
			t.Errorf("%v, %d bytes, %v %v", has, len(got.Text), err, err2)
		}
	})
}

// A client and a server of which one is older keep to the methods for whole texts and their limit.
func TestLargeTextWithAnOlderSide(t *testing.T) {
	s := newStation(t, 0)
	dir := t.TempDir()
	older := []string{proto.CapScreenDelta, proto.CapFilesSudo}
	for name, size := range map[string]int{"small": 1 << 20, "large": 1<<20 + 1} {
		if err := os.WriteFile(filepath.Join(dir, name), bytes.Repeat([]byte("x"), size), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	e := editorAt(t, s, older...)
	at := api.FilesAt{Root: dir, Path: "small"}
	small, large := e.read(at, nil), e.read(api.FilesAt{Root: dir, Path: "large"}, nil)
	if small.Status != api.FileText || len(small.Text) != 1<<20 || small.Limit != 1<<20 || large.Status != api.FileTooLarge || large.Size != 1<<20+1 {
		t.Errorf("%s, %s of %d bytes, limit %d", small.Status, large.Status, large.Size, large.Limit)
	}
	e.while(func() {
		saved, err := e.x.Save(t.Context(), textOf(at, small, small.Text[1:]), nil)
		_, tooLarge := e.x.Save(t.Context(), textOf(at, small, small.Text+"x"), nil)
		if err != nil || saved.Status != api.FileSaved || !errors.Is(tooLarge, texts.ErrOutdated) {
			t.Errorf("%+v %v, %v", saved, err, tooLarge)
		}
	})
	if got, _ := os.ReadFile(filepath.Join(dir, "small")); len(got) != 1<<20-1 {
		t.Errorf("%d bytes", len(got))
	}
}
