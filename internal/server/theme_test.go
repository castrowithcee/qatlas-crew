package server

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

const (
	askColors  = "\x1b]10;?\x07\x1b]11;?\x07\x1b]12;?\x07\x1b]4;1;?\x07"
	askScheme  = "\x1b[?996n"
	follow2031 = "\x1b[?2031h"
	nowDark    = "\x1b[?997;1n"
	nowLight   = "\x1b[?997;2n"
	cursorDone = "\x1b[6n" // answered last, so all before it is answered
)

var darkTheme = api.ClientTheme{
	Foreground: "#eeeeee", Background: "#111111", Cursor: "#abcdef",
	Palette: map[uint8]string{1: "#aa0000"}, Scheme: api.SchemeDark,
}

var lightTheme = api.ClientTheme{
	Foreground: "#111111", Background: "#ffffff", Cursor: "#123456",
	Palette: map[uint8]string{1: "#bb0000"}, Scheme: api.SchemeLight,
}

// answers is what the program gets for the queries in ask.
func answers(t *testing.T, term *fakeTerm, ask string) string {
	t.Helper()
	term.taken()
	term.print(t, ask+cursorDone)
	var got string
	testutil.WaitFor(t, deadline, "the answers", func() bool {
		got += term.taken()
		return strings.Contains(got, "R")
	})
	got = got[:strings.Index(got, "R")] // a report may follow
	return got[:strings.LastIndex(got, "\x1b[")]
}

// followScheme has the program follow the appearance, and waits until that is known.
func followScheme(t *testing.T, term *fakeTerm) {
	t.Helper()
	term.print(t, follow2031)
	term.print(t, "") // taken
}

// colorAnswers is the answer to askColors. Colors are given as in a report.
func colorAnswers(th api.ClientTheme) string {
	rgb := func(c string) string {
		return "rgb:" + c[1:3] + c[1:3] + "/" + c[3:5] + c[3:5] + "/" + c[5:7] + c[5:7] + "\x07"
	}
	return "\x1b]10;" + rgb(th.Foreground) + "\x1b]11;" + rgb(th.Background) + "\x1b]12;" + rgb(th.Cursor) +
		"\x1b]4;1;" + rgb(th.Palette[1])
}

// waitReport waits for what the program is told on its own.
func waitReport(t *testing.T, term *fakeTerm, want string) {
	t.Helper()
	testutil.WaitFor(t, deadline, "the report", func() bool { return strings.Contains(term.typed(), want) })
	if got := term.taken(); got != want {
		t.Errorf("the program was told %q, want %q", got, want)
	}
}

func TestProgramsSeeTheColorsOfTheClient(t *testing.T) {
	_, fake, c, term, _ := onePane(t)
	// The palette is built in; the other colors are unknown.
	if got := answers(t, term, "\x1b]10;?\x07\x1b]11;?\x07\x1b]12;?\x07"+askScheme); got != "" {
		t.Errorf("answered %q before a report", got)
	}
	followScheme(t, term)
	c.must(api.MethodClientTheme, darkTheme, nil)
	waitReport(t, term, nowDark)
	if got, want := answers(t, term, askColors+askScheme), colorAnswers(darkTheme)+nowDark; got != want {
		t.Errorf("answers %q, want %q", got, want)
	}

	// A pane that starts after the report, and a popup.
	c.space(api.Launch{})
	later := fake.next(t)
	if got, want := answers(t, later, askColors+askScheme), colorAnswers(darkTheme)+nowDark; got != want {
		t.Errorf("a new pane answers %q, want %q", got, want)
	}
	popup := run(c, c.state().View.Pane, api.CommandInPopup)
	inPopup := fake.next(t)
	if got := answers(t, inPopup, askColors); got != colorAnswers(darkTheme) {
		t.Errorf("a popup answers %q", got)
	}
	followScheme(t, inPopup)
	term.taken()
	c.must(api.MethodClientTheme, lightTheme, nil)
	waitReport(t, term, nowLight)
	waitReport(t, inPopup, nowLight)
	c.must(api.MethodPopupClose, api.Target{ID: popup.Pane}, nil)
}

// As herdr's appearance_with_matching_background_is_immediate and
// appearance_baseline_establish_and_clear_are_immediate, see
// THIRD_PARTY_NOTICES.md.
func TestAppearanceAndBackgroundArriveTogether(t *testing.T) {
	_, _, c, term, _ := onePane(t)
	followScheme(t, term)
	c.must(api.MethodClientTheme, api.ClientTheme{Background: "#111111", Scheme: api.SchemeDark}, nil)
	waitReport(t, term, nowDark)
	c.must(api.MethodClientTheme, api.ClientTheme{Background: "#ffffff", Scheme: api.SchemeLight}, nil)
	waitReport(t, term, nowLight)
	if got, want := answers(t, term, "\x1b]11;?\x07"), "\x1b]11;rgb:ffff/ffff/ffff\x07"; got != want {
		t.Errorf("background %q, want %q", got, want)
	}
	// Without a scheme the queries stay unanswered and nothing is reported.
	c.must(api.MethodClientTheme, api.ClientTheme{Background: "#222222"}, nil)
	testutil.WaitFor(t, deadline, "no scheme", func() bool { return answers(t, term, askScheme) == "" })
}

func TestColorsOfAProgramStayInItsPane(t *testing.T) {
	_, fake, c, term, _ := onePane(t)
	c.space(api.Launch{})
	other := fake.next(t)
	term.print(t, "\x1b]10;#010101\x07\x1b]11;#020202\x07\x1b]12;#030303\x07\x1b]4;1;#040404\x07")
	own := api.ClientTheme{Foreground: "#010101", Background: "#020202", Cursor: "#030303",
		Palette: map[uint8]string{1: "#040404"}}
	schemes := map[string]string{api.SchemeDark: nowDark, api.SchemeLight: nowLight}
	for _, th := range []api.ClientTheme{darkTheme, lightTheme} {
		c.must(api.MethodClientTheme, th, nil)
		testutil.WaitFor(t, deadline, "the other pane", func() bool {
			return answers(t, other, askColors) == colorAnswers(th)
		})
		testutil.WaitFor(t, deadline, "the scheme", func() bool {
			return answers(t, term, askScheme) == schemes[th.Scheme]
		})
		if got := answers(t, term, askColors); got != colorAnswers(own) {
			t.Errorf("own colors %q", got)
		}
	}
}

func TestColorsOfTheClientThatActedLast(t *testing.T) {
	s, fake, c, term, pane := onePane(t)
	second, _ := s.attach(80, 24)
	followScheme(t, term)
	c.typeText(pane, "a")
	term.taken()
	c.must(api.MethodClientTheme, darkTheme, nil)
	waitReport(t, term, nowDark)

	// A client that did not act last changes nothing.
	second.must(api.MethodClientTheme, lightTheme, nil)
	if got := answers(t, term, askColors); got != colorAnswers(darkTheme) {
		t.Errorf("answers %q after the report of an idle client", got)
	}
	second.must(api.MethodClientFocus, api.ClientFocus{Focused: true}, nil)
	waitReport(t, term, nowLight)
	term.taken()
	c.typeText(pane, "a")
	testutil.WaitFor(t, deadline, "the input and the report", func() bool {
		got := term.typed() // in either order
		return got == "a"+nowDark || got == nowDark+"a"
	})

	// A client that names nothing keeps the last colors.
	third, _ := s.attach(80, 24)
	third.must(api.MethodClientTheme, api.ClientTheme{}, nil)
	if got := answers(t, term, askColors); got != colorAnswers(darkTheme) {
		t.Errorf("answers %q with a silent client in front", got)
	}

	// The one that acted last is gone: a report of another one counts.
	third.conn.Close()
	testutil.WaitFor(t, deadline, "the client to leave", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.active == nil
	})
	term.taken()
	second.must(api.MethodClientTheme, lightTheme, nil)
	waitReport(t, term, nowLight)

	// Without any client the last colors stay, also for new panes.
	space := c.state().Spaces[0].ID
	second.conn.Close()
	c.conn.Close()
	testutil.WaitFor(t, deadline, "all clients to leave", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return len(s.clients) == 0
	})
	script := s.connect()
	script.must(api.MethodTabCreate, api.TabCreate{Space: space}, nil)
	for _, tm := range []*fakeTerm{term, fake.next(t)} {
		if got, want := answers(t, tm, askColors+askScheme), colorAnswers(lightTheme)+nowLight; got != want {
			t.Errorf("without a client %q, want %q", got, want)
		}
	}
	script.wantCode(api.CodeNotAttached, api.MethodClientTheme, darkTheme)
}

func TestInvalidColorsAreRefused(t *testing.T) {
	_, _, c, term, _ := onePane(t)
	c.must(api.MethodClientTheme, darkTheme, nil)
	for _, bad := range []any{
		api.ClientTheme{Foreground: "red"},
		api.ClientTheme{Background: "#12345g"},
		api.ClientTheme{Cursor: "#" + strings.Repeat("1", 1000)},
		api.ClientTheme{Palette: map[uint8]string{0: ""}},
		api.ClientTheme{Scheme: "dim"},
		map[string]any{"palette": map[string]string{"256": "#000000"}},
	} {
		c.wantCode(api.CodeInvalid, api.MethodClientTheme, bad)
	}
	testutil.WaitFor(t, deadline, "the accepted colors", func() bool {
		return answers(t, term, askColors) == colorAnswers(darkTheme)
	})
}

// cells returns the cells of a pane as the client knows them.
func (c *testClient) cells(pane state.ID) []proto.Cell {
	c.mu.Lock()
	defer c.mu.Unlock()
	if v := c.views[pane]; v != nil && v.Screen() != nil {
		return append([]proto.Cell(nil), v.Screen().Cells...)
	}
	return nil
}

func TestTheColorsDoNotChangeTheScreen(t *testing.T) {
	s, _, c, term, pane := onePane(t)
	// Default, palette and inverse text, then lines erased with and without a color.
	term.print(t, "plain \x1b[31mred\x1b[0m \x1b[7minv\x1b[0m\r\n\x1b[41m\x1b[K\x1b[0m\r\n\x1b[Kdone")
	c.waitScreen(pane, "done")
	before := c.cells(pane)
	c.must(api.MethodClientTheme, darkTheme, nil)
	testutil.WaitFor(t, deadline, "the colors", func() bool {
		return answers(t, term, askColors) == colorAnswers(darkTheme)
	})
	fresh, _ := s.attach(80, 24) // reads the whole screen anew
	fresh.waitScreen(pane, "done")
	after := fresh.cells(pane)
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("cell %d changed from %+v to %+v", i, before[i], after[i])
		}
	}
}

func TestContinuedPanesFollowTheColors(t *testing.T) {
	fake := newFake()
	h := startHolder(t, fake, 0)
	s := h.server()
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	term := fake.next(t)
	c.must(api.MethodClientTheme, darkTheme, nil)
	term.print(t, follow2031+"\x1b]11;#020202\x07ready")
	c.waitScreen(made.Pane, "ready")
	s.leave()

	s = h.server()
	c, _ = s.attach(80, 24)
	c.waitScreen(made.Pane, "ready")
	term.taken()
	c.must(api.MethodClientTheme, lightTheme, nil)
	testutil.WaitFor(t, deadline, "the report", func() bool { return strings.Contains(term.typed(), nowLight) })
	want := lightTheme
	want.Background = "#020202" // the program's own
	if got := answers(t, term, askColors); got != colorAnswers(want) {
		t.Errorf("answers %q, want %q", got, colorAnswers(want))
	}
	s.stop()
}
