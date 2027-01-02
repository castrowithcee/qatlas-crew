package server

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func bigPNG(size int) []byte {
	out := bytes.Repeat([]byte("0123456789"), size/10+1)[:size]
	copy(out, "\x89PNG\r\n\x1a\n")
	return out
}

func serveIn(t *testing.T, starter pty.Starter, dir string) *testServer {
	t.Helper()
	addr := testAddr(t)
	l, err := proto.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	return serveOn(t, starter, addr, l, nil, func(o *Options) { o.StateDir, o.SaveEvery = dir, time.Hour })
}

func pastedIn(t *testing.T, dir string) []string {
	t.Helper()
	list, err := filepath.Glob(filepath.Join(globEscape(dir), pastedFolder, "*"))
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// pasteImage sends an image in parts of the given size.
func (c *testClient) pasteImage(pane state.ID, image []byte, part int) {
	c.t.Helper()
	for at := 0; at < len(image); at += part {
		c.must(api.MethodPanePasteImage, api.PanePasteImage{
			Pane: pane, Size: len(image), Offset: at, Data: image[at:min(at+part, len(image))],
		}, nil)
	}
}

func TestPastedImage(t *testing.T) {
	dir, fake := t.TempDir(), newFake()
	s := serveIn(t, fake, dir)
	c, _ := s.attach(80, 24)
	pane := c.space(api.Launch{}).Pane
	term := fake.next(t)
	term.print(t, "\x1b[?2004hready")
	c.waitScreen(pane, "ready")
	term.front(pty.Process{Name: "claude", Args: []string{"claude"}})

	image := bigPNG(300_001)
	c.pasteImage(pane, image, 70_000)
	files := pastedIn(t, dir)
	if len(files) != 1 || filepath.Ext(files[0]) != ".png" {
		t.Fatalf("kept %q", files)
	}
	if got, err := os.ReadFile(files[0]); err != nil || !bytes.Equal(got, image) {
		t.Errorf("the file differs, %v", err)
	}
	term.waitInput(t, "\x1b[200~"+files[0]+"\x1b[201~")
	if runtime.GOOS != "windows" {
		for path, want := range map[string]os.FileMode{files[0]: 0o600, filepath.Dir(files[0]): 0o700} {
			if st, err := os.Stat(path); err != nil || st.Mode().Perm() != want {
				t.Errorf("%s has %v, want %v", path, st.Mode(), want)
			}
		}
	}
	c.pasteImage(pane, []byte("GIF89a..."), 100)
	if len(pastedIn(t, dir)) != 2 {
		t.Error("the second image took the place of the first")
	}
	s.log.lacks(t, filepath.Base(files[0]))
	s.stop()
	if _, err := os.Stat(filepath.Dir(files[0])); !os.IsNotExist(err) {
		t.Errorf("the images outlive the session: %v", err)
	}
}

func TestPastedImageRefused(t *testing.T) {
	dir, fake := t.TempDir(), newFake()
	s := serveIn(t, fake, dir)
	c, _ := s.attach(80, 24)
	hidden := c.space(api.Launch{}).Pane
	fake.next(t)
	pane := c.space(api.Launch{}).Pane
	term := fake.next(t)
	image := bigPNG(100)
	part := func(pane state.ID, size, from, to int) api.PanePasteImage {
		return api.PanePasteImage{Pane: pane, Size: size, Offset: from, Data: image[from:to]}
	}
	refuse := func(code string, p api.PanePasteImage) {
		t.Helper()
		c.wantCode(code, api.MethodPanePasteImage, p)
	}
	refuse(api.CodeInvalid, part(hidden, 100, 0, 100))
	refuse(api.CodeNotFound, part("pn_none", 100, 0, 100))
	refuse(api.CodeInvalid, part(pane, api.MaxPasteImage+1, 0, 50))
	refuse(api.CodeInvalid, part(pane, 0, 0, 0))
	refuse(api.CodeInvalid, part(pane, -1, 0, 50))
	refuse(api.CodeInvalid, part(pane, 50, 0, 100)) // more than announced
	refuse(api.CodeInvalid, part(pane, 100, 50, 100))
	refuse(api.CodeInvalid, api.PanePasteImage{Pane: pane, Size: 100, Offset: -1, Data: image})
	refuse(api.CodeInvalid, api.PanePasteImage{Pane: pane, Size: 7, Data: []byte("# Tasks")})

	// A part that does not fit ends the transfer.
	for _, wrong := range []api.PanePasteImage{
		part(pane, 100, 60, 100), part(pane, 100, 40, 100), part(pane, 99, 50, 99), part(hidden, 100, 50, 100), part(pane, 100, 50, 50),
	} {
		c.must(api.MethodPanePasteImage, part(pane, 100, 0, 50), nil)
		refuse(api.CodeInvalid, wrong)
		refuse(api.CodeInvalid, part(pane, 100, 50, 100))
	}

	stranger := s.connect()
	stranger.wantCode(api.CodeNotAttached, api.MethodPanePasteImage, part(pane, 100, 0, 100))
	c.must(api.MethodPanePasteImage, part(pane, 100, 0, 50), nil)
	stranger.wantCode(api.CodeNotAttached, api.MethodPanePasteImage, part(pane, 100, 50, 100))

	// Nobody would know of a file whose path does not get through.
	term.mu.Lock()
	term.full = true
	term.mu.Unlock()
	refuse(api.CodeInputFull, part(pane, 100, 0, 100))
	if files := pastedIn(t, dir); len(files) != 0 || term.typed() != "" {
		t.Errorf("kept %q, typed %q", files, term.typed())
	}
}

// Only a complete image leaves a file, whatever ends the transfer.
func TestPasteImageBreaksOff(t *testing.T) {
	dir, fake := t.TempDir(), newFake()
	s := serveIn(t, fake, dir)
	c, _ := s.attach(80, 24)
	pane := c.space(api.Launch{}).Pane
	term := fake.next(t)
	image := bigPNG(100)
	start := api.PanePasteImage{Pane: pane, Size: 100, Data: image[:50]}
	c.must(api.MethodPanePasteImage, start, nil)
	if err := c.conn.Close(); err != nil {
		t.Fatal(err)
	}
	wait(t, "the end of the connection", c.ended)

	c, _ = s.attach(80, 24)
	c.wantCode(api.CodeInvalid, api.MethodPanePasteImage,
		api.PanePasteImage{Pane: pane, Size: 100, Offset: 50, Data: image[50:]})
	c.must(api.MethodPanePasteImage, start, nil)
	c.pasteImage(pane, image, 100) // a new one instead of the rest
	if files := pastedIn(t, dir); len(files) != 1 {
		t.Errorf("kept %q", files)
	} else {
		term.waitInput(t, filepath.Base(files[0]))
	}

	c.space(api.Launch{}) // the session goes on without the pane
	c.must(api.MethodPaneFocus, api.Target{ID: pane}, nil)
	c.must(api.MethodPanePasteImage, start, nil)
	c.must(api.MethodPaneClose, api.Target{ID: pane}, nil)
	c.wantCode(api.CodeNotFound, api.MethodPanePasteImage,
		api.PanePasteImage{Pane: pane, Size: 100, Offset: 50, Data: image[50:]})
	if files := pastedIn(t, dir); len(files) != 1 {
		t.Errorf("kept %q", files)
	}
}

// Images last as long as the programs that were told of them.
func TestPastedImagesAndTheNextServer(t *testing.T) {
	fake := newFake()
	h := startHolder(t, fake, 0)
	s := h.server()
	c, _ := s.attach(80, 24)
	c.pasteImage(c.space(api.Launch{}).Pane, bigPNG(100), 100)
	fake.next(t)
	s.leave()
	if files := pastedIn(t, h.dir); len(files) != 1 {
		t.Fatalf("a handover left %q", files)
	}
	s = h.server()
	s.attach(80, 24)
	if files := pastedIn(t, h.dir); len(files) != 1 {
		t.Errorf("the next server left %q", files)
	}
	s.stop()
	if files := pastedIn(t, h.dir); len(files) != 0 {
		t.Errorf("the end left %q", files)
	}

	// What a killed server has left, whose programs are gone.
	put(t, filepath.Join(h.dir, pastedFolder, "image-1.png"), "x")
	fresh := startHolder(t, newFake(), 0)
	fresh.dir = h.dir
	fresh.server().attach(80, 24)
	if files := pastedIn(t, h.dir); len(files) != 0 {
		t.Errorf("the next session has %q", files)
	}
}

// globEscape keeps a folder name from being read as a pattern. Windows has no escape character.
func globEscape(dir string) string {
	if filepath.Separator == '\\' {
		return strings.NewReplacer("[", "[[]").Replace(dir)
	}
	return strings.NewReplacer(`\`, `\\`, "[", `\[`, "*", `\*`, "?", `\?`).Replace(dir)
}
