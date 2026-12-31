package ui

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/ui/appearance"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	linkA = "https://example.invalid/a"
	linkB = "https://example.invalid/b"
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

// underlined returns the underlined cells of the drawn frame as "col,row" of
// the pane.
func (f *fixture) underlined() []string {
	f.settle()
	c := newCanvas(f.model.width, f.model.height, f.model.method)
	f.model.draw(c)
	t := f.model.tiles(f.model.layout())[0]
	var out []string
	for y := range t.inner.Height {
		for x := range t.inner.Width {
			if c.CellAt(t.inner.X+x, t.inner.Y+y).Style.Underline != uv.UnderlineNone {
				out = append(out, fmt.Sprintf("%d,%d", x, y))
			}
		}
	}
	return out
}

func (f *fixture) point(col, row int, mod tea.KeyMod) {
	t := f.model.tiles(f.model.layout())[0]
	f.send(tea.MouseMotionMsg{X: t.inner.X + col, Y: t.inner.Y + row, Mod: mod})
}

func cellsOf(row, from, to int) (out []string) {
	for x := from; x <= to; x++ {
		out = append(out, fmt.Sprintf("%d,%d", x, row))
	}
	return out
}

func TestCtrlUnderlinesTheLinkUnderThePointer(t *testing.T) {
	f, _ := linked(t, map[string][2]int{linkA: {0, 2}, linkB: {3, 5}}, "aaabbb plain")
	want := func(cells []string) {
		t.Helper()
		if got := f.underlined(); !slices.Equal(got, cells) {
			t.Errorf("underlined %q, want %q", got, cells)
		}
	}
	f.point(1, 0, 0)
	want(nil)
	f.point(1, 0, tea.ModCtrl)
	want(cellsOf(0, 0, 2))
	f.point(4, 0, tea.ModCtrl)
	want(cellsOf(0, 3, 5))
	f.point(4, 0, 0)
	want(nil)
	// A terminal that reports Ctrl itself needs no movement.
	f.send(tea.KeyPressMsg{Code: tea.KeyLeftCtrl, Mod: tea.ModCtrl})
	want(cellsOf(0, 3, 5))
	f.send(tea.KeyReleaseMsg{Code: tea.KeyLeftCtrl})
	want(nil)
	f.point(4, 0, tea.ModCtrl)
	f.send(tea.BlurMsg{})
	want(nil)
	f.point(4, 0, tea.ModCtrl)
	f.send(tea.KeyPressMsg{Code: 'x', Text: "x"})
	want(nil)
}

func TestALinkStaysOneAcrossRows(t *testing.T) {
	f := start(t, wide, 10, onePane)
	id := f.client.Focused()
	var cols int
	f.show(id, func(s *proto.Screen) {
		cols = int(s.Cols)
		for i := cols - 2; i <= cols+1; i++ {
			s.Cells[i] = proto.Cell{Text: "x", Link: linkA}
		}
	})
	f.point(0, 1, tea.ModCtrl)
	want := append(cellsOf(0, cols-2, cols-1), cellsOf(1, 0, 1)...)
	if got := f.underlined(); !slices.Equal(got, want) {
		t.Errorf("underlined %q, want %q", got, want)
	}
	rows := strings.Split(f.model.View().Content, "\n")
	open := func(row string) string {
		_, after, _ := strings.Cut(row, "\x1b]8;")
		seq, _, _ := strings.Cut(after, "\x07")
		return seq
	}
	if a, b := open(rows[2]), open(rows[3]); a != b || !strings.HasPrefix(a, "id=") || !strings.HasSuffix(a, ";"+linkA) {
		t.Errorf("rows open %q and %q", a, b)
	}
}

// What programs mark as a link to a web page reaches the terminal as OSC 8.
func TestProgramLinksReachTheTerminal(t *testing.T) {
	const url = "https://host.invalid/tmp/a%20b;c"
	f, _ := linked(t, map[string][2]int{url: {0, 2}}, "a b")
	look.Use(look.Resolve("terminal", tui.ProfileANSI16, appearance.State{})) // nothing but the link around the text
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

func TestCtrlUnderlinesAnAddressInTheText(t *testing.T) {
	f, id := linked(t, nil, "see https://example.invalid/x")
	f.server.Answer(api.MethodPaneLink, func(json.RawMessage) (any, string) {
		return api.Link{URL: "https://example.invalid/x", Spans: []api.LinkSpan{{Row: 0, Start: 4, End: 28}}}, ""
	})
	f.point(6, 0, tea.ModCtrl)
	ask := fmt.Sprintf(`pane.link_at {"pane":%q,"col":6,"row":0}`, id)
	f.want(ask)
	if got := f.underlined(); !slices.Equal(got, cellsOf(0, 4, 28)) {
		t.Errorf("underlined %q", got)
	}
	f.point(9, 0, tea.ModCtrl) // known already
	f.want()
	// A new screen is asked about again.
	s := clienttest.Screen(int(f.client.Screen(id).Cols), int(f.client.Screen(id).Rows), "see https://example.invalid/x", "more")
	f.server.Show(id, s)
	testutil.WaitFor(t, deadline, "the next question", func() bool {
		f.send(wakeMsg{})
		return len(f.requests()) > 0
	})
	f.point(9, 0, 0)
	if got := f.underlined(); got != nil {
		t.Errorf("underlined %q without Ctrl", got)
	}
}
