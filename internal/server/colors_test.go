package server

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// looks are the colors of a default cell, of a cell with palette color 1 and of
// a blank cell on an untouched line.
type looks struct{ fg, bg, indexed, blank proto.Color }

var (
	unchanged = looks{indexed: proto.Color{Kind: proto.ColorIndexed, A: 1}}
	ownRed    = proto.Color{Kind: proto.ColorRGB, A: 0x11}
	ownGreen  = proto.Color{Kind: proto.ColorRGB, B: 0x22}
	ownBlue   = proto.Color{Kind: proto.ColorRGB, C: 0x33}
)

// waitLooks waits until the client, which gets changes only, and one that reads
// the whole screen anew both show want.
func waitLooks(t *testing.T, s *testServer, c *testClient, pane state.ID, what string, want looks) {
	t.Helper()
	read := func(c *testClient) looks {
		cells := c.cells(pane)
		if len(cells) == 0 {
			return looks{}
		}
		last := cells[len(cells)-1]
		return looks{cells[0].Fg, cells[0].Bg, cells[1].Fg, last.Bg}
	}
	if !testutil.Wait(deadline, func() bool { return read(c) == want }) {
		t.Fatalf("%s: %+v, want %+v", what, read(c), want)
	}
	fresh, _ := s.attach(80, 24)
	fresh.waitScreen(pane, "dp")
	if got := read(fresh); got != want {
		t.Errorf("%s after connecting again: %+v, want %+v", what, got, want)
	}
}

func TestPanesShowTheColorsOfTheirProgram(t *testing.T) {
	s, _, c, term, pane := onePane(t)
	c.must(api.MethodClientTheme, darkTheme, nil)
	testutil.WaitFor(t, deadline, "the colors", func() bool {
		return answers(t, term, askColors) == colorAnswers(darkTheme)
	})
	term.print(t, "d\x1b[31mp\x1b[0m")
	c.waitScreen(pane, "dp")
	waitLooks(t, s, c, pane, "at the start", unchanged)

	steps := []struct {
		what, output string
		want         looks
	}{
		{"OSC 10", "\x1b]10;#110000\x07", looks{fg: ownRed, indexed: unchanged.indexed}},
		{"OSC 11", "\x1b]11;#002200\x07", looks{fg: ownRed, bg: ownGreen, indexed: unchanged.indexed, blank: ownGreen}},
		{"OSC 110", "\x1b]110\x07", looks{bg: ownGreen, indexed: unchanged.indexed, blank: ownGreen}},
		{"OSC 111", "\x1b]111\x07", unchanged},
		{"OSC 4", "\x1b]4;1;#000033\x07", looks{indexed: ownBlue}},
		{"OSC 104", "\x1b]104\x07", unchanged},
	}
	for _, step := range steps {
		term.print(t, step.output)
		waitLooks(t, s, c, pane, step.what, step.want)
	}
}

func TestPanesShowTheReversedScreen(t *testing.T) {
	s, _, c, term, pane := onePane(t)
	c.must(api.MethodClientTheme, darkTheme, nil)
	testutil.WaitFor(t, deadline, "the colors", func() bool {
		return answers(t, term, askColors) == colorAnswers(darkTheme)
	})
	term.print(t, "d\x1b[31mp\x1b[0m\x1b[?5h")
	c.waitScreen(pane, "dp")
	reversed := func(th api.ClientTheme) looks {
		theme, err := parseTheme(th)
		if err != nil {
			t.Fatal(err)
		}
		fg, bg := theme.colors.Foreground, theme.colors.Background
		rgbFg := proto.Color{Kind: proto.ColorRGB, A: bg.R, B: bg.G, C: bg.B}
		rgbBg := proto.Color{Kind: proto.ColorRGB, A: fg.R, B: fg.G, C: fg.B}
		return looks{rgbFg, rgbBg, unchanged.indexed, rgbBg}
	}
	waitLooks(t, s, c, pane, "reversed", reversed(darkTheme))
	c.typeText(pane, "x") // the colors follow the client that acted last
	c.must(api.MethodClientTheme, lightTheme, nil)
	waitLooks(t, s, c, pane, "reversed in other colors", reversed(lightTheme))
	term.print(t, "\x1b[?5l")
	waitLooks(t, s, c, pane, "reversed back", unchanged)
}
