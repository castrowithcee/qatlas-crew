package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/clipboard"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const somePNG = "\x89PNG\r\n\x1a\nrest-of-image"

var ctrlV = tea.Key{Code: 'v', Mod: tea.ModCtrl}

// startAway shows a session on another machine, with the setting key.
func startAway(t *testing.T, key string, lacks ...string) *fixture {
	t.Helper()
	side := &Sidebar{Narrow: func() int { return 0 }, Host: "build", ImagePasteKey: func() string { return key }}
	return startSide(t, wide, 24, side, func(s *state.Session) { s.NewSpace("one", "") }, lacks...)
}

// holds puts an image or an error on the clipboard.
func (f *fixture) holds(data string, err error) {
	f.model.image.read = func() ([]byte, error) { return []byte(data), err }
}

// inShort returns the requests in short: the data of an image, else the method.
func (f *fixture) inShort() string {
	f.t.Helper()
	var out []string
	for _, r := range f.requests() {
		method, params, _ := strings.Cut(r, " ")
		var p struct {
			Data []byte  `json:"data"`
			Text string  `json:"text"`
			Key  api.Key `json:"key"`
		}
		if err := json.Unmarshal([]byte(params), &p); err != nil {
			f.t.Fatal(err)
		}
		text := p.Text + string(p.Data)
		if method == api.MethodPaneKey {
			text = strings.TrimSuffix(string(p.Key.Rune)+" up", map[bool]string{false: " up"}[p.Key.Action == api.KeyRelease])
		}
		out = append(out, method+" "+text)
	}
	return strings.Join(out, ", ")
}

func (f *fixture) wantInShort(what, want string) {
	f.t.Helper()
	if got := f.inShort(); got != want {
		f.t.Errorf("%s: got %q, want %q", what, got, want)
	}
}

const (
	sentImage = api.MethodPanePasteImage + " " + somePNG
	sentKey   = api.MethodPaneKey + " v"
)

// The cases follow herdr (src/client/tests/mod.rs,
// clipboard_image_paste_bridge_triggers_on_configured_key_and_empty_paste).
func TestImagePasteKey(t *testing.T) {
	f := startAway(t, "ctrl+v")
	f.holds(somePNG, nil)
	f.send(tea.KeyPressMsg(ctrlV), tea.KeyReleaseMsg(ctrlV))
	f.wantInShort("an image", sentImage)
	if f.model.hint.text != "Image sent" || f.model.hint.bad {
		t.Errorf("says %q", f.model.hint.text)
	}
	f.send(tea.PasteMsg{})
	f.wantInShort("an empty paste", sentImage)
	f.send(tea.PasteMsg{Content: "text"}, tea.KeyPressMsg{Code: 'v', Text: "v"})
	f.wantInShort("text", api.MethodPanePaste+" text, "+sentKey)

	f.holds("", clipboard.ErrNoImage)
	f.send(tea.KeyPressMsg(ctrlV), tea.KeyReleaseMsg(ctrlV))
	f.wantInShort("no image", sentKey+", "+sentKey+" up")
	f.send(tea.PasteMsg{})
	f.wantInShort("an empty paste without an image", "")

	off := startAway(t, "")
	off.holds(somePNG, nil)
	off.send(tea.KeyPressMsg(ctrlV))
	off.wantInShort("no key", sentKey)
	off.send(tea.PasteMsg{})
	off.wantInShort("no key, but an empty paste", sentImage)
}

func TestImagesStayOnThisMachine(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a.png")
	if err := os.WriteFile(file, []byte(somePNG), 0o600); err != nil {
		t.Fatal(err)
	}
	here := startAway(t, "ctrl+v")
	here.model.side.Host = ""
	for what, f := range map[string]*fixture{"here": here, "an older server": startAway(t, "ctrl+v", proto.CapPasteImage)} {
		f.model.image.read = func() ([]byte, error) {
			t.Errorf("%s: the clipboard was read", what)
			return nil, clipboard.ErrNoImage
		}
		f.send(tea.KeyPressMsg(ctrlV), tea.PasteMsg{}, tea.PasteMsg{Content: file})
		f.wantInShort(what, sentKey+", "+api.MethodPanePaste+" "+file)
	}
}

func TestDroppedImageIsSent(t *testing.T) {
	f := startAway(t, "ctrl+v")
	file := filepath.Join(t.TempDir(), "a b.png")
	drop := tea.PasteMsg{Content: `"` + file + `"`}
	f.send(drop)
	f.wantInShort("a missing file", api.MethodPanePaste+` "`+file+`"`)
	if err := os.WriteFile(file, []byte(somePNG), 0o600); err != nil {
		t.Fatal(err)
	}
	f.send(drop)
	f.wantInShort("a file", sentImage)
}

func TestImageThatIsTooLarge(t *testing.T) {
	f := startAway(t, "ctrl+v")
	f.holds("", clipboard.ErrTooLarge)
	f.send(tea.KeyPressMsg(ctrlV), tea.KeyReleaseMsg(ctrlV))
	f.wantInShort("nothing", "")
	f.snapshot("image_too_large")

	f.holds(somePNG, nil)
	f.server.Answer(api.MethodPanePasteImage, func(json.RawMessage) (any, string) {
		return "the image could not be written there", api.CodeInvalid
	})
	f.send(tea.KeyPressMsg(ctrlV))
	f.settle()
	if h := f.model.hint; !h.bad || h.text != "Image not sent: the image could not be written there" {
		t.Errorf("says %q", h.text)
	}
}

// What is typed while the clipboard is read stays behind the key.
func TestTypingWaitsForTheClipboard(t *testing.T) {
	for _, c := range []struct {
		image string
		err   error
		want  string
	}{
		{"", clipboard.ErrNoImage, sentKey + ", " + sentKey + " up, " + api.MethodPaneKey + " j"},
		{somePNG, nil, sentImage + ", " + api.MethodPaneKey + " j"},
	} {
		f := startAway(t, "ctrl+v")
		f.holds(c.image, c.err)
		_, reading := f.model.Update(tea.KeyPressMsg(ctrlV))
		repeated := ctrlV
		repeated.IsRepeat = true
		f.send(tea.KeyPressMsg(repeated), tea.KeyReleaseMsg(ctrlV), tea.KeyPressMsg{Code: 'j', Text: "j"})
		f.wantInShort("while it is read", "")
		f.run(reading)
		f.wantInShort("then", c.want)
		if len(f.model.swallowed) != 0 {
			t.Errorf("swallows %v", f.model.swallowed)
		}
	}
}

func TestImageGoesToThePopup(t *testing.T) {
	f := startAway(t, "ctrl+v")
	f.holds(somePNG, nil)
	f.model.float = &floating{pane: popupID, room: api.Size{Cols: 38, Rows: 8}}
	f.send(tea.KeyPressMsg(ctrlV))
	got := strings.Join(f.requests(), "\n")
	if !strings.Contains(got, `pane.paste_image {"pane":"`+string(popupID)+`"`) {
		t.Errorf("got %s", got)
	}
}
