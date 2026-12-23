package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// linked shows one pane with the given lines and links the cells of each link
// from a first to a last index.
func linked(t *testing.T, links map[string][2]int, lines ...string) (*fixture, state.ID) {
	t.Helper()
	f := start(t, wide, 10, onePane)
	id := f.client.Focused()
	f.show(id, func(s *proto.Screen) {
		for url, at := range links {
			for i := at[0]; i <= at[1]; i++ {
				s.Cells[i].Link = url
			}
		}
	}, lines...)
	f.server.Requests()
	return f, id
}

// What ls --hyperlink marks reaches the terminal as OSC 8.
func TestProgramLinksReachTheTerminal(t *testing.T) {
	const url = "file://host.invalid/tmp/a%20b;c"
	f, _ := linked(t, map[string][2]int{url: {0, 2}}, "a b")
	content := f.model.View().Content
	screen := uv.NewScreenBuffer(f.model.width, f.model.height)
	uv.NewStyledString(content).Draw(screen, screen.Bounds())
	var out strings.Builder
	r := uv.NewTerminalRenderer(&out, []string{"TERM=xterm-256color"})
	r.SetColorProfile(colorprofile.TrueColor)
	r.SetFullscreen(true)
	r.Resize(f.model.width, f.model.height)
	r.Render(screen.RenderBuffer)
	if err := r.Flush(); err != nil {
		t.Fatal(err)
	}
	for _, got := range []string{content, out.String()} {
		start := strings.Index(got, ";"+url+"\x07a b\x1b]8;;\x07")
		if start < 0 || !strings.Contains(got[:start], "\x1b]8;id=") {
			t.Errorf("no hyperlink around the text in %q", got)
		}
	}
}

func TestUnsafeLinksAreNotWritten(t *testing.T) {
	c := newCanvas(4, 1, 0)
	for _, url := range []string{"http://a/\x1b]0;x\x07", "http://a/\x07", "http://a/\u009c",
		"http://a/" + strings.Repeat("x", proto.MaxLinkLen)} {
		c.row(0, 0, 4, []proto.Cell{{Text: "x", Link: url}}, notSelected)
		if got := c.render(); strings.Contains(got, "]8;") {
			t.Errorf("%q written as %q", url, got)
		}
	}
}
