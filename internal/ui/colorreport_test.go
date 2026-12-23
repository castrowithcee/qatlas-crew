package ui

import (
	"image/color"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

var (
	nearBlack = color.RGBA{R: 17, G: 17, B: 17, A: 255}
	white     = color.RGBA{R: 255, G: 255, B: 255, A: 255}
)

// reports returns the parameters of the color reports since the last call.
func (f *fixture) themes() []string {
	f.t.Helper()
	var out []string
	for _, r := range f.requests() {
		if params, ok := strings.CutPrefix(r, api.MethodClientTheme+" "); ok {
			out = append(out, params)
		}
	}
	return out
}

func (f *fixture) wantThemes(want ...string) {
	f.t.Helper()
	if got := f.themes(); !slices.Equal(got, want) {
		f.t.Errorf("got reports\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func bg(c color.Color) tea.Msg { return tea.BackgroundColorMsg{Color: c} }

// darkTerminal is a user interface whose terminal has reported to be dark.
func darkTerminal(t *testing.T) *fixture {
	t.Helper()
	f := start(t, wide, 30, nil)
	f.send(bg(nearBlack), uv.DarkColorSchemeEvent{})
	f.themes()
	return f
}

const (
	darkDark   = `{"background":"#111111","scheme":"dark"}`
	lightLight = `{"background":"#ffffff","scheme":"light"}`
)

func TestSchemeWaitsForTheBackgroundNotForOtherColors(t *testing.T) {
	f := darkTerminal(t)
	f.send(uv.LightColorSchemeEvent{})
	f.wantThemes()
	f.send(tea.ForegroundColorMsg{Color: nearBlack})
	f.wantThemes(`{"foreground":"#111111","background":"#111111","scheme":"dark"}`)
	f.send(uv.UnknownOscEvent("\x1b]4;1;rgb:ffff/ffff/ffff\a"), paletteDueMsg{})
	f.wantThemes(`{"foreground":"#111111","background":"#111111","palette":{"1":"#ffffff"},"scheme":"dark"}`)
	f.send(bg(white))
	f.wantThemes(`{"foreground":"#111111","background":"#ffffff","palette":{"1":"#ffffff"},"scheme":"light"}`)
	f.clock.advance(schemeWait)
	f.send(schemeDueMsg{})
	f.wantThemes()
}

func TestSchemeWithAMatchingBackgroundIsImmediate(t *testing.T) {
	f := darkTerminal(t)
	f.send(bg(white))
	f.wantThemes(`{"background":"#ffffff","scheme":"dark"}`)
	f.send(uv.LightColorSchemeEvent{})
	f.wantThemes(lightLight)

	// Without reports of changes the background names both.
	g := start(t, wide, 30, nil)
	g.send(bg(nearBlack))
	g.wantThemes(darkDark)
	g.send(tea.FocusMsg{}, bg(white))
	g.wantThemes(lightLight)
}

func TestSchemeWaitEndsWithTime(t *testing.T) {
	f := darkTerminal(t)
	f.send(uv.LightColorSchemeEvent{})
	f.clock.advance(schemeWait - time.Nanosecond)
	f.send(schemeDueMsg{})
	f.wantThemes()
	f.clock.advance(time.Nanosecond)
	f.send(schemeDueMsg{})
	f.wantThemes(`{"background":"#111111","scheme":"light"}`)
	f.send(schemeDueMsg{}, bg(nearBlack))
	f.wantThemes()
}

func TestSchemeChangesDoNotExtendTheWait(t *testing.T) {
	f := darkTerminal(t)
	f.send(uv.LightColorSchemeEvent{})
	f.clock.advance(schemeWait / 2)
	f.send(uv.DarkColorSchemeEvent{}) // back, and the background matches
	f.send(uv.LightColorSchemeEvent{})
	f.wantThemes()
	f.clock.advance(schemeWait)
	f.send(schemeDueMsg{})
	f.wantThemes(`{"background":"#111111","scheme":"light"}`)

	// Without a background nothing ends the wait but its first deadline.
	g := start(t, wide, 30, nil)
	g.send(uv.DarkColorSchemeEvent{})
	g.wantThemes(`{"scheme":"dark"}`) // the first is not waited for
	g.send(uv.LightColorSchemeEvent{})
	g.clock.advance(schemeWait / 2)
	g.send(uv.DarkColorSchemeEvent{}, uv.LightColorSchemeEvent{})
	g.clock.advance(schemeWait / 2)
	g.send(schemeDueMsg{})
	g.wantThemes(`{"scheme":"light"}`)
}

func TestSilentTerminalHoldsNothingUp(t *testing.T) {
	f := start(t, wide, 30, nil)
	f.send(tea.FocusMsg{})
	f.send(keys("x")...)
	got := f.requests()
	if slices.ContainsFunc(got, func(r string) bool { return strings.HasPrefix(r, api.MethodClientTheme) }) {
		t.Errorf("reported nothing known: %v", got)
	}
	if !slices.ContainsFunc(got, func(r string) bool { return strings.HasPrefix(r, api.MethodPaneKey) }) {
		t.Errorf("the key did not arrive: %v", got)
	}
}

func TestPartialAnswersAreGatheredAndOnlyNewsIsReported(t *testing.T) {
	f := start(t, wide, 30, nil)
	f.send(tea.CursorColorMsg{Color: white})
	f.wantThemes(`{"cursor":"#ffffff"}`)
	f.send(uv.UnknownOscEvent("\x1b]4;0;rgb:11/11/11\a"), uv.UnknownOscEvent("\x1b]4;255;#ffffff\x1b\\"),
		uv.UnknownOscEvent("\x1b]4;256;#ffffff\a"), uv.UnknownOscEvent("\x1b]4;3;rgb:zz/11/11\a"),
		uv.UnknownOscEvent("\x1b]4;4;nonsense\a"), tea.ForegroundColorMsg{}, tea.CursorColorMsg{})
	f.wantThemes()
	f.send(paletteDueMsg{})
	full := `{"cursor":"#ffffff","palette":{"0":"#111111","255":"#ffffff"}}`
	f.wantThemes(full)
	f.send(tea.CursorColorMsg{Color: white}, uv.UnknownOscEvent("\x1b]4;0;rgb:11/11/11\a"), paletteDueMsg{})
	f.wantThemes()
}

// 256 answers come at once, with the first keys behind them.
func TestAnswersAboutThePaletteDrawNothing(t *testing.T) {
	f, _, _ := withAreas(t, wide, 12)
	f.model.View()
	f.send(uv.UnknownOscEvent("\x1b]4;1;rgb:11/11/11\a"))
	if f.model.dirty {
		t.Error("the screen is drawn anew")
	}
}

func TestOldServerIsNotAskedAgain(t *testing.T) {
	f := start(t, wide, 30, nil)
	f.server.Refuse(api.MethodClientTheme, api.CodeUnknownMethod)
	f.send(bg(nearBlack))
	if got := f.themes(); len(got) != 1 {
		t.Fatalf("got %v", got)
	}
	f.send(bg(white))
	f.wantThemes()
	if f.bells != 0 || f.client.Notice() != "" {
		t.Errorf("%d bells, notice %q", f.bells, f.client.Notice())
	}
}

// arrive decodes what the terminal writes, one read cut off by a pause at a time.
func (f *fixture) arrive(chunks ...string) {
	var decoder uv.EventDecoder
	for _, chunk := range chunks {
		for b := []byte(chunk); len(b) > 0; {
			n, event := decoder.Decode(b)
			if k, ok := event.(uv.KeyPressEvent); ok {
				f.send(tea.KeyPressMsg(k))
			} else {
				f.send(event)
			}
			b = b[n:]
		}
	}
}

func TestAnswersNeverReachAProgram(t *testing.T) {
	for name, open := range map[string][]string{"pane": nil, "prefix": {"ctrl+b"}, "dialog": {"ctrl+b", "shift+d"}} {
		t.Run(name, func(t *testing.T) {
			f := start(t, wide, 30, nil)
			f.send(keys(open...)...)
			f.requests()
			f.arrive("\x1b]4;1;rgb:1111/2222/3333\a", "\x1b]99;something\x1b\\", "\x1b]10;rgb:1111/2222/3333\a",
				"\x1b]4;2;rgb:11", "11/2222/3333\a", "\x1b]4;3;rg", "b:ffff/0000/abcd\x1b\\", "\x1b]11;rgb:ffff/ff", "ff/ffff\a")
			for _, r := range f.requests() {
				if strings.HasPrefix(r, "pane.") {
					t.Errorf("sent %s", r)
				}
			}
		})
	}
}

func TestTypingAfterACutAnswerArrives(t *testing.T) {
	f := start(t, wide, 30, nil)
	f.arrive("\x1b]4;2;rgb:11")
	f.send(keys("x", "a")...)
	f.arrive("\x1b]4;2;rgb:11")
	f.clock.advance(replyWait)
	f.send(keys("b")...)
	var typed int
	for _, r := range f.requests() {
		if strings.HasPrefix(r, api.MethodPaneKey) {
			typed++
		}
	}
	if typed != 3 {
		t.Errorf("%d keys arrived, want 3", typed)
	}
}

func TestInsideWSL(t *testing.T) {
	for release, want := range map[string]bool{"6.8.0-generic": false, "5.15.90.1-microsoft-standard-WSL2": true} {
		read := func(string) ([]byte, error) { return []byte(release), nil }
		if got := insideWSL(read, func(string) string { return "" }); got != want {
			t.Errorf("%s: %t", release, got)
		}
	}
	none := func(string) ([]byte, error) { return nil, fs.ErrNotExist }
	if !insideWSL(none, func(key string) string { return key }) {
		t.Error("the environment was not read")
	}
}
