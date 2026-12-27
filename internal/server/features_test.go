package server

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// onePane starts a server with an attached client and one pane.
func onePane(t *testing.T) (*testServer, *fakeStarter, *testClient, *fakeTerm, state.ID) {
	t.Helper()
	fake := newFake()
	s := startServer(t, fake)
	c, _ := s.attach(80, 24)
	made := c.space(api.Launch{})
	term := fake.next(t)
	c.waitStarted(made.Pane)
	return s, fake, c, term, made.Pane
}

// waitStarted waits until the pane knows its program, which fakeStarter.next
// does not: until then the server keeps input back and asks the program nothing.
func (c *testClient) waitStarted(pane state.ID) {
	c.t.Helper()
	testutil.WaitFor(c.t, deadline, "the program", func() bool {
		return slices.ContainsFunc(c.state().Panes, func(p api.Pane) bool {
			return p.ID == pane && p.Status == api.StatusRunning
		})
	})
}

func (c *testClient) status(pane state.ID) (out proto.Status) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if v := c.views[pane]; v != nil && v.Screen() != nil {
		out = v.Screen().Status
	}
	return out
}

func (c *testClient) waitScreenStatus(pane state.ID, what string, ok func(proto.Status) bool) {
	c.t.Helper()
	testutil.WaitFor(c.t, deadline, what, func() bool { return ok(c.status(pane)) })
}

// taken returns and clears what the program was sent.
func (f *fakeTerm) taken() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.input.String()
	f.input.Reset()
	return out
}

func (c *testClient) sends(term *fakeTerm, want, method string, params any) {
	c.t.Helper()
	term.taken()
	c.must(method, params, nil)
	if got := term.taken(); got != want {
		c.t.Errorf("%s %+v sent %q, want %q", method, params, got, want)
	}
}

func (c *testClient) mouse(m api.PaneMouse) string {
	c.t.Helper()
	var res api.MouseResult
	c.must(api.MethodPaneMouse, m, &res)
	return res.Route
}

func lines(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "line %d\r\n", i)
	}
	return b.String()
}

func TestKeysAndPasteFollowTheProgramsModes(t *testing.T) {
	_, _, c, term, pane := onePane(t)
	up := api.PaneKey{Pane: pane, Key: api.Key{Code: api.KeyUp}}
	c.sends(term, "\x1b[A", api.MethodPaneKey, up)
	c.sends(term, "a b", api.MethodPanePaste, api.PanePaste{Pane: pane, Text: "a b"})
	// Guarded, a text with line breaks goes in only bracketed.
	c.sends(term, "c d", api.MethodPanePaste, api.PanePaste{Pane: pane, Text: "c d", NeedBracketed: true})
	lines := api.PanePaste{Pane: pane, Text: "one\ntwo\n", NeedBracketed: true}
	c.wantCode(api.CodeInvalid, api.MethodPanePaste, lines)
	c.wantCode(api.CodeInvalid, api.MethodPanePaste, api.PanePaste{Pane: pane, Text: "one\r", NeedBracketed: true})
	if got := term.taken(); got != "" {
		t.Errorf("a refused paste sent %q", got)
	}
	term.print(t, "\x1b[?1h\x1b[?2004hready")
	c.waitScreen(pane, "ready")
	c.sends(term, "\x1bOA", api.MethodPaneKey, up)
	term.taken()
	c.must(api.MethodPanePaste, api.PanePaste{Pane: pane, Text: "x\x1b[201~"}, nil)
	if got := term.taken(); got != "\x1b[200~x[201~\x1b[201~" {
		t.Errorf("bracketed paste sent %q", got)
	}
	c.must(api.MethodPanePaste, lines, nil)
	if got := term.taken(); !strings.HasPrefix(got, "\x1b[200~one") || !strings.HasSuffix(got, "\x1b[201~") {
		t.Errorf("guarded paste sent %q", got)
	}
	c.sends(term, "q", api.MethodPaneKey, api.PaneKey{Pane: pane, Key: api.Key{Rune: 'q'}})
}

func TestMouseGoesWhereTheProgramWantsIt(t *testing.T) {
	_, _, c, term, pane := onePane(t)
	term.print(t, lines(100))
	c.waitScreen(pane, "line 99")
	press := api.PaneMouse{Pane: pane, Button: api.ButtonLeft, Col: 2, Row: 1}
	wheel := api.PaneMouse{Pane: pane, Button: api.WheelUp}
	if r := c.mouse(press); r != api.MouseToClient {
		t.Errorf("click without mouse mode: %q", r)
	}
	if r := c.mouse(wheel); r != api.MouseScrolled {
		t.Errorf("wheel without mouse mode: %q", r)
	}
	c.waitScreenStatus(pane, "scrolled by the wheel", func(s proto.Status) bool {
		return s.Scroll.Offset == vt.WheelScrollLines && s.Mouse == proto.MouseOff && s.Scroll.Total > 100
	})
	term.print(t, "\x1b[?1000h\x1b[?1006h")
	c.waitScreenStatus(pane, "mouse mode", func(s proto.Status) bool { return s.Mouse == proto.MouseButtons })
	term.taken()
	if r := c.mouse(press); r != api.MouseToProgram {
		t.Errorf("click in mouse mode: %q", r)
	}
	if got := term.taken(); got != "\x1b[<0;3;2M" {
		t.Errorf("click sent %q", got)
	}
	c.waitScreenStatus(pane, "the click to follow the output", func(s proto.Status) bool { return s.Scroll.Offset == 0 })
	if r := c.mouse(wheel); r != api.MouseToProgram || !strings.HasPrefix(term.taken(), "\x1b[<64;") {
		t.Errorf("wheel in mouse mode: %q", r)
	}
	term.print(t, "\x1b[?1003h")
	c.waitScreenStatus(pane, "motion mode", func(s proto.Status) bool { return s.Mouse == proto.MouseMotion })
}

func TestScrollbackAndPageKeys(t *testing.T) {
	_, _, c, term, pane := onePane(t)
	term.print(t, lines(100))
	c.waitScreen(pane, "line 99")
	offset := func(want uint32) {
		t.Helper()
		c.waitScreenStatus(pane, fmt.Sprintf("offset %d", want), func(s proto.Status) bool { return s.Scroll.Offset == want })
	}
	c.must(api.MethodPaneScroll, api.PaneScroll{Pane: pane, Lines: 10}, nil)
	offset(10)
	c.must(api.MethodPaneScroll, api.PaneScroll{Pane: pane, Lines: -3}, nil)
	offset(7)
	c.must(api.MethodPaneScrollTo, api.PaneScrollTo{Pane: pane, Offset: 20}, nil)
	offset(20)
	c.typeText(pane, "x")
	offset(0)
	pageUp := api.PaneKey{Pane: pane, Key: api.Key{Code: api.KeyPageUp}}
	c.sends(term, "", api.MethodPaneKey, pageUp)
	offset(24)
	c.sends(term, "", api.MethodPaneKey, api.PaneKey{Pane: pane, Key: api.Key{Code: api.KeyPageDown}})
	offset(0)
	term.print(t, "\x1b[?1049halt")
	c.waitScreen(pane, "alt")
	c.sends(term, "\x1b[5~", api.MethodPaneKey, pageUp)
	term.waitSize(t, 80, 24) // the alternate screen has no scrollbar column
}

func TestSelectionAndLinks(t *testing.T) {
	_, _, c, term, pane := onePane(t)
	term.print(t, "hello world http://example.com/a.\r\n\x1b]8;;https://example.com/b\x07here\x1b]8;;\x07 "+
		"\x1b]8;;file:///etc\x07no\x1b]8;;\x07")
	c.waitScreen(pane, "here no")
	at := func(col, row int) api.PaneCell { return api.PaneCell{Pane: pane, Col: col, Row: row} }
	text := func() string {
		var out api.SelectionText
		c.must(api.MethodPaneSelection, api.Target{ID: pane}, &out)
		return out.Text
	}
	active := func(method string, p any) bool {
		var out api.Selected
		c.must(method, p, &out)
		return out.Active
	}
	if active(api.MethodPaneSelectBegin, api.PaneSelectBegin{PaneCell: at(0, 0)}) || text() != "" {
		t.Error("a click selected something")
	}
	term.print(t, "\x1b[5;1Hmore output") // a drag begins while the program draws
	c.waitScreen(pane, "more output")
	if !active(api.MethodPaneSelectExtend, at(4, 0)) || text() != "hello" {
		t.Errorf("selection %q", text())
	}
	c.waitScreenStatus(pane, "the selection in the frame", func(s proto.Status) bool {
		return s.Selection == proto.Selection{Active: true, EndX: 4}
	})
	if !active(api.MethodPaneSelectWord, at(7, 0)) || text() != "world" {
		t.Errorf("word %q", text())
	}
	c.must(api.MethodPaneSelectClear, api.Target{ID: pane}, nil)
	c.waitScreenStatus(pane, "no selection", func(s proto.Status) bool { return !s.Selection.Active })
	if !active(api.MethodPaneSelectBegin, api.PaneSelectBegin{PaneCell: at(3, 1), Lines: true}) {
		t.Error("no line selected")
	}
	for cell, want := range map[api.PaneCell]string{
		at(20, 0): "http://example.com/a", at(1, 1): "https://example.com/b", at(6, 1): "", at(0, 0): "",
	} {
		var link api.Link
		c.must(api.MethodPaneLink, cell, &link)
		if link.URL != want {
			t.Errorf("link at %d,%d = %q, want %q", cell.Col, cell.Row, link.URL, want)
		}
	}
}

func TestFocusReports(t *testing.T) {
	_, fake, c, term, first := onePane(t)
	term.print(t, "\x1b[?1004hready")
	c.waitScreen(first, "ready")
	report := func(want string) {
		t.Helper()
		term.waitInput(t, want)
		term.taken()
	}
	c.must(api.MethodClientFocus, api.ClientFocus{}, nil)
	report("\x1b[O")
	c.must(api.MethodClientFocus, api.ClientFocus{Focused: true}, nil)
	report("\x1b[I")
	var made api.Created
	c.must(api.MethodPaneSplit, api.PaneSplit{Pane: first, Direction: api.Right, Focus: true}, &made)
	fake.next(t)
	report("\x1b[O")
	var focused api.Target
	c.must(api.MethodPaneFocusDirection, api.PaneDirection{Pane: made.Pane, Direction: api.Left}, &focused)
	if focused.ID != first {
		t.Errorf("focused %q", focused.ID)
	}
	report("\x1b[I")
}

func TestProgramCopiesToTheClientThatActs(t *testing.T) {
	s, _, c, term, pane := onePane(t)
	other, _ := s.attach(80, 24)
	c.typeText(pane, "x")
	term.print(t, "\x1b]52;c;aGVsbG8=\x07done")
	e := c.waitEvent(api.EventClipboard, func(api.Event) bool { return true })
	if e.Text != "hello" || e.Pane != pane {
		t.Errorf("clipboard %+v", e)
	}
	other.waitScreen(pane, "done")
	other.mu.Lock()
	defer other.mu.Unlock()
	for _, ev := range other.events {
		if ev.name == api.EventClipboard {
			t.Error("the other client got the text too")
		}
	}
}

func TestLayoutMethods(t *testing.T) {
	_, fake, c, term, first := onePane(t)
	term.waitSize(t, 79, 24)
	var made api.Created
	c.must(api.MethodPaneSplit, api.PaneSplit{Pane: first, Direction: api.Right, Focus: true}, &made)
	second := fake.next(t)
	term.waitSize(t, 38, 24) // halves, less the scrollbar and on the left the line between them
	second.waitSize(t, 39, 24)
	c.must(api.MethodPaneRatio, api.PaneRatio{Pane: made.Pane, Side: api.Left, Ratio: 0.75}, nil)
	term.waitSize(t, 58, 24)
	second.waitSize(t, 19, 24)
	c.wantCode(api.CodeInvalid, api.MethodPaneRatio, api.PaneRatio{Pane: first, Side: api.Left, Ratio: 0.5})
	c.must(api.MethodPaneZoom, api.Target{ID: made.Pane}, nil)
	second.waitSize(t, 79, 24)
	c.must(api.MethodPaneZoom, api.Target{ID: made.Pane}, nil)
	second.waitSize(t, 19, 24)
	c.must(api.MethodPaneSwap, api.PaneSwap{Pane: made.Pane, Direction: api.Left}, nil)
	term.waitSize(t, 19, 24)
	second.waitSize(t, 58, 24)
	c.must(api.MethodPaneSwap, api.PaneSwap{Pane: made.Pane, With: first}, nil)
	second.waitSize(t, 19, 24)

	c.must(api.MethodPaneRename, api.Rename{ID: first, Name: "left"}, nil)
	c.must(api.MethodSpaceRename, api.Rename{ID: made.Space, Name: "work"}, nil)
	c.must(api.MethodTabRename, api.Rename{ID: made.Tab, Name: "one"}, nil)
	var tab api.Created
	c.must(api.MethodTabCreate, api.TabCreate{Space: made.Space}, &tab)
	c.must(api.MethodTabMove, api.TabMove{ID: tab.Tab, Space: made.Space}, nil)
	var other api.Created
	c.must(api.MethodSpaceCreate, api.SpaceCreate{}, &other)
	c.must(api.MethodSpaceMove, api.SpaceMove{ID: other.Space}, nil)
	var st api.State
	c.must(api.MethodStateGet, nil, &st)
	if st.Spaces[0].ID != other.Space || st.Spaces[1].Name != "work" || st.Spaces[1].Tabs[0].ID != tab.Tab ||
		st.Spaces[1].Tabs[2].Name != "one" || st.Spaces[1].Tabs[1].Root.Pane.Name != "left" {
		t.Errorf("state %+v %+v", st.Spaces[0], st.Spaces[1])
	}
}

func TestPaneMethodsRefuseBadArguments(t *testing.T) {
	_, _, c, _, pane := onePane(t)
	gone := state.ID("pn_nope")
	for method, params := range map[string]any{
		api.MethodPaneKey:          api.PaneKey{Pane: gone, Key: api.Key{Rune: 'a'}},
		api.MethodPaneMouse:        api.PaneMouse{Pane: gone},
		api.MethodPanePaste:        api.PanePaste{Pane: gone},
		api.MethodPaneScroll:       api.PaneScroll{Pane: gone},
		api.MethodPaneScrollTo:     api.PaneScrollTo{Pane: gone},
		api.MethodPaneSelectExtend: api.PaneCell{Pane: gone},
		api.MethodPaneSelection:    api.Target{ID: gone},
		api.MethodPaneZoom:         api.Target{ID: gone},
		api.MethodPaneRename:       api.Rename{ID: gone},
		api.MethodTabMove:          api.TabMove{ID: "tb_nope"},
		api.MethodSpaceMove:        api.SpaceMove{ID: "sp_nope"},
	} {
		c.wantCode(api.CodeNotFound, method, params)
	}
	for _, k := range []api.Key{
		{}, {Code: api.KeyF25 + 1}, {Code: -1}, {Rune: 'a', Repeat: maxRepeat + 1}, {Rune: 'a', Action: 9},
		{Rune: 'a', Mods: 1 << 6}, {Rune: 'a', Text: strings.Repeat("a", maxKeyText+1)}, {Rune: 0xD800},
	} {
		c.wantCode(api.CodeInvalid, api.MethodPaneKey, api.PaneKey{Pane: pane, Key: k})
	}
	for _, m := range []api.PaneMouse{{Col: -1}, {Row: proto.MaxDim}, {Button: 99}, {Action: 9}} {
		m.Pane = pane
		c.wantCode(api.CodeInvalid, api.MethodPaneMouse, m)
	}
	c.wantCode(api.CodeTooLarge, api.MethodPanePaste, api.PanePaste{Pane: pane, Text: strings.Repeat("a", maxPaste+1)})
	c.wantCode(api.CodeInvalid, api.MethodPaneScrollTo, api.PaneScrollTo{Pane: pane, Offset: -1})
	c.wantCode(api.CodeInvalid, api.MethodPaneSelectWord, api.PaneCell{Pane: pane, Col: -1})
	c.wantCode(api.CodeInvalid, api.MethodPaneRatio, api.PaneRatio{Pane: pane, Side: api.Left, Ratio: 2})
	c.wantCode(api.CodeInvalid, api.MethodPaneRatio, api.PaneRatio{Pane: pane, Side: "aslant"})
	c.wantCode(api.CodeInvalid, api.MethodPaneSwap, api.PaneSwap{Pane: pane})
	c.wantCode(api.CodeInvalid, api.MethodPaneRename, api.Rename{ID: pane, Name: "a\nb"})
}

// The protocol and the emulator number keys, mouse events and underlines the
// same way.
func TestWireNumbersMatchTheEmulator(t *testing.T) {
	for name, pair := range map[string][2]int{
		"rune": {int(api.KeyRune), int(vt.KeyRune)}, "enter": {int(api.KeyEnter), int(vt.KeyEnter)},
		"page up": {int(api.KeyPageUp), int(vt.KeyPageUp)}, "menu": {int(api.KeyMenu), int(vt.KeyMenu)},
		"volume": {int(api.KeyVolumeMute), int(vt.KeyVolumeMute)}, "super": {int(api.KeyRightSuper), int(vt.KeyRightSuper)},
		"f1": {int(api.KeyF1), int(vt.KeyF1)}, "f25": {int(api.KeyF25), int(vt.KeyF25)},
		"meta": {int(api.ModMeta), int(vt.ModMeta)}, "release": {int(api.KeyRelease), int(vt.KeyRelease)},
		"motion": {int(api.MouseMotion), int(vt.MouseMotion)}, "wheel": {int(api.WheelRight), int(vt.WheelRight)},
		"underline": {int(proto.UnderlineSingle), int(vt.UnderlineSingle)},
		"dashed":    {int(proto.UnderlineDashed), int(vt.UnderlineDashed)},
	} {
		if pair[0] != pair[1] {
			t.Errorf("%s: %d and %d", name, pair[0], pair[1])
		}
	}
}
