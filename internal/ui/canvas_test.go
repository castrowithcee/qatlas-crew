package ui

import (
	"image/color"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// terminalOutput is what the program wrote, read while it still runs.
type terminalOutput struct {
	mu  sync.Mutex
	all strings.Builder
}

func (o *terminalOutput) Write(b []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.all.Write(b)
}

func (o *terminalOutput) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.all.String()
}

func TestProgramColorsLeaveUnchanged(t *testing.T) {
	for name, env := range map[string][]string{
		"true color":   {"TERM=xterm-256color", "COLORTERM=truecolor"},
		"no COLORTERM": {"TERM=xterm-256color"},
		"NO_COLOR":     {"TERM=xterm-256color", "COLORTERM=truecolor", "NO_COLOR=1"},
		"basic TERM":   {"TERM=xterm", "NO_COLOR=1"},
	} {
		t.Run(name, func(t *testing.T) {
			f := start(t, 30, 6, onePane)
			f.show(f.client.Focused(), func(s *proto.Screen) {
				s.Cells[0].Fg = proto.Color{Kind: proto.ColorRGB, A: 11, B: 22, C: 33}
				s.Cells[0].Bg = proto.Color{Kind: proto.ColorRGB, A: 44, B: 55, C: 66}
			}, "X\ufffdY")
			out := &terminalOutput{}
			f.model.colors.profile = tui.DetectColorProfile(out, env)
			p := tea.NewProgram(f.model, append(programOptions(), tea.WithInput(nil), tea.WithOutput(out),
				tea.WithEnvironment(env), tea.WithWindowSize(30, 6))...)
			done := make(chan error, 1)
			go func() {
				_, err := p.Run()
				done <- err
			}()
			testutil.WaitFor(t, deadline, "the first frame", func() bool { return strings.Contains(out.String(), "Y") })
			p.Kill()
			<-done
			got := out.String()
			for _, want := range []string{"38;2;11;22;33", "48;2;44;55;66", "\ufffd"} {
				if !strings.Contains(got, want) {
					t.Errorf("%q is missing in %q", want, got)
				}
			}
		})
	}
}

func TestOwnColorsFitTheTerminal(t *testing.T) {
	from := color.RGBA{250, 10, 10, 0xff}
	for profile, want := range map[tui.ColorProfile]string{
		tui.ProfileTrueColor: "\x1b[38;2;250;10;10m",
		tui.ProfileANSI256:   "\x1b[38;5;196m",
		tui.ProfileANSI16:    "\x1b[91m",
		tui.ProfileMono:      "",
	} {
		c := newCanvas(1, 1, ansi.WcWidth)
		c.profile = profile
		c.SetCell(0, 0, &uv.Cell{Content: "x", Width: 1, Style: uv.Style{Fg: from}})
		if s := c.CellAt(0, 0).Style; s.String() != want && !(want == "" && s.IsZero()) {
			t.Errorf("profile %v: got %q, want %q", profile, s.String(), want)
		}
	}
}

func TestReplacementCharacterShows(t *testing.T) {
	c := newCanvas(1, 1, ansi.WcWidth)
	for in, want := range map[string]string{
		"\ufffd": "\ufffd", "\xff": "\ufffd", "\x1b": " ", "\u202e": " ", "a\u202e": " ", "": " ",
	} {
		if got := c.fit(in, 1); got != want {
			t.Errorf("fit(%q) = %q, want %q", in, got, want)
		}
	}
}
