package cli

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/texts"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/files"
)

// fileDesk is the interface with a file beside a terminal.
type fileDesk struct {
	*editor
	m       *ui.Model
	file    *files.File
	msgs    chan tea.Msg
	longest time.Duration // that the interface took for one thing
}

func fileDeskAt(t *testing.T, s *station, dir, name string) *fileDesk {
	t.Helper()
	e := editorAt(t, s, clientCapabilities...)
	w := &fileDesk{editor: e, msgs: make(chan tea.Msg, 1000)}
	w.m = ui.NewModel(e.c, api.Size{Cols: 200, Rows: 50}, &ui.Sidebar{Narrow: func() int { return 0 }, Host: "other"},
		func(c *client.Client, tab *state.Tab) ui.Area {
			w.file = files.NewFile(c, tab.Dir, tab.Path)
			return w.file
		})
	w.do(tea.WindowSizeMsg{Width: 200, Height: 50})
	sp, _ := e.c.Tab()
	e.c.OpenTab(api.TabOpen{Kind: state.KindFile, Space: sp.ID, Dir: dir, Path: name, Side: api.Right},
		func(_ api.TabOpened, err error) {
			if err != nil {
				t.Error(err)
			}
		})
	return w
}

func (w *fileDesk) do(msg tea.Msg) {
	began := time.Now()
	_, cmd := w.m.Update(msg)
	w.longest = max(w.longest, time.Since(began))
	w.run(cmd)
}

func (w *fileDesk) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		switch msg := cmd().(type) {
		case nil:
		case tea.BatchMsg:
			for _, one := range msg {
				w.run(one)
			}
		default:
			select {
			case w.msgs <- msg:
			case <-w.t.Context().Done():
			}
		}
	}()
}

func (w *fileDesk) screen() string {
	began := time.Now()
	out := w.m.View().Content
	w.longest = max(w.longest, time.Since(began))
	return ansi.Strip(out)
}

// until runs the interface until want is on the screen, and types into the terminal meanwhile. It returns how many of the
// keys have come back.
func (w *fileDesk) until(pane state.ID, want string) (keys int) {
	w.t.Helper()
	limit := time.After(deadline)
	before := w.echo(pane)
	typed := before
	for w.longest = 0; ; {
		if w.echo(pane) >= typed {
			w.c.Send(api.MethodPaneInput, api.PaneInput{Pane: pane, Data: []byte("k")})
			typed++
		}
		select {
		case <-w.c.Wake():
			w.do(ui.Wake())
		case msg := <-w.msgs:
			w.do(msg)
		case <-limit:
			w.t.Fatalf("no %q\n%s", want, w.screen())
		}
		if strings.Contains(w.screen(), want) {
			return w.echo(pane) - before
		}
	}
}

func (w *fileDesk) echo(pane state.ID) (n int) {
	if s := w.c.Screen(pane); s != nil {
		for _, cell := range s.Cells {
			n += strings.Count(cell.Text, "k")
		}
	}
	return n
}

// A file of 20 MiB is opened, changed and saved in the interface, here and over a line to another machine, while the
// terminal beside it goes on.
func TestEditALargeFile(t *testing.T) {
	plain := bytes.Repeat([]byte("ä line of text\r\n"), texts.MaxText/17-1)
	wide := []byte{0xff, 0xfe}
	for range texts.MaxWhole / 40 { // which makes twice as many bytes
		for _, c := range utf16.Encode([]rune("a line of wide text, with 40 characters\n")) {
			wide = binary.LittleEndian.AppendUint16(wide, c)
		}
	}
	for name, tt := range map[string]struct {
		delay time.Duration
		raw   []byte
		typed []byte
	}{
		"here":               {0, plain, []byte("X")},
		"on another machine": {time.Millisecond, plain, []byte("X")},
		"UTF-16":             {0, wide, []byte{'X', 0}},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStation(t, tt.delay)
			dir := t.TempDir()
			path := filepath.Join(dir, "a.txt")
			if err := os.WriteFile(path, tt.raw, 0o600); err != nil {
				t.Fatal(err)
			}
			w := fileDeskAt(t, s, dir, "a.txt")
			pane := w.c.Focused()
			step := func(what, want string, keys ...tea.KeyPressMsg) {
				t.Helper()
				began := time.Now()
				for _, k := range keys {
					w.do(k)
				}
				typed := w.until(pane, want)
				t.Logf("%s: %v with %d keys, the longest step took %v", what, time.Since(began).Round(time.Millisecond), typed, w.longest.Round(time.Millisecond))
				if (what == "open" || what == "save") && len(tt.raw) > 10<<20 && typed < 3 {
					t.Errorf("the terminal stood still: %d keys", typed)
				}
			}
			step("open", " line of ")
			w.do(tea.KeyPressMsg{Code: 'e', Text: "e"})
			step("edit", "Generate")
			step("type", "● modified", tea.KeyPressMsg{Code: 'X', Text: "X"})
			step("save", "Saved.", tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
			at := len(tt.raw) - len(bytes.TrimPrefix(tt.raw, []byte{0xff, 0xfe}))
			want := append(append(append([]byte{}, tt.raw[:at]...), tt.typed...), tt.raw[at:]...)
			if got, _ := os.ReadFile(path); !bytes.Equal(got, want) {
				t.Errorf("the file differs in more than the change: %d bytes, want %d", len(got), len(want))
			}
			w.file.Close()
		})
	}
}
