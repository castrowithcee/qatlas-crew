// The test cases in this file are adapted from herdr (src/pane/terminal.rs and
// crates/ghostty-vt/src/lib.rs), Copyright herdr contributors, licensed under
// the Apache License 2.0. See THIRD_PARTY_NOTICES.md.

package vt

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
)

func writeNumberedLines(e *Emulator, count int) {
	for i := range count {
		e.Write(fmt.Appendf(nil, "%06d\r\n", i))
	}
}

func TestScrollbackControlsRoundTripAndClamp(t *testing.T) {
	e := newEmulator(t, 80, 3)
	writeNumberedLines(e, 1000)
	before := e.ScrollInfo()
	if before.MaxOffset == 0 || before.OffsetFromBottom != 0 {
		t.Fatalf("before scrolling: %+v", before)
	}
	for _, offset := range []int{0, before.MaxOffset / 2, before.MaxOffset, 1 << 40} {
		e.SetScrollOffset(offset)
		after := e.ScrollInfo()
		if want := min(offset, after.MaxOffset); after.OffsetFromBottom != want {
			t.Errorf("offset %d: got %d, want %d", offset, after.OffsetFromBottom, want)
		}
	}
	if !strings.Contains(visibleText(t, e), "000000") {
		t.Error("top of scrollback not visible")
	}
}

func TestShortResizeKeepsFollowingOutput(t *testing.T) {
	for _, initial := range []string{"", "seed\r\n"} {
		e := newEmulator(t, 10, 3)
		e.Write([]byte(initial))
		mustResize(t, e, 10, 3, 0, 0)
		e.Write([]byte("000000\r\n000001\r\n000002\r\n000003\r\n000004"))
		if got := e.ScrollInfo().OffsetFromBottom; got != 0 {
			t.Errorf("initial %q: offset %d, want 0", initial, got)
		}
		if !strings.Contains(visibleText(t, e), "000004") {
			t.Errorf("initial %q: newest line not visible", initial)
		}
	}
}

func TestResizeRemovingScrollbackRestoresFollow(t *testing.T) {
	e := newEmulator(t, 10, 3)
	e.Write([]byte("000000\r\n000001\r\n000002\r\n000003\r\n000004"))
	e.SetScrollOffset(1)
	mustResize(t, e, 10, 5, 0, 0)
	if got := e.ScrollInfo().MaxOffset; got != 0 {
		t.Fatalf("max offset after resize = %d, want 0", got)
	}
	e.Write([]byte("\r\n000005\r\n000006"))
	if got := e.ScrollInfo().OffsetFromBottom; got != 0 {
		t.Errorf("offset = %d, want 0", got)
	}
	if !strings.Contains(visibleText(t, e), "000006") {
		t.Error("newest line not visible")
	}
}

func TestResizeShrinksBothAxesWithCursorAtBottom(t *testing.T) {
	e := newEmulator(t, 8, 4)
	e.Write([]byte("alpha\r\nbeta\r\ngamma\r\ndelta"))
	mustResize(t, e, 7, 3, 8, 16)
	if got := visibleText(t, e); got != "beta\ngamma\ndelta\n" {
		t.Errorf("visible text = %q", got)
	}
	if got, want := e.ScrollInfo(), (Scroll{OffsetFromBottom: 0, MaxOffset: 1, Rows: 3}); got != want {
		t.Errorf("scroll = %+v, want %+v", got, want)
	}
}

func TestResizeReflowKeepsScrolledViewport(t *testing.T) {
	e := newEmulator(t, 12, 4)
	for i := range 40 {
		e.Write(fmt.Appendf(nil, "WRAP-%03d-abcdefghijklmnopqrstuvwxyz\r\n", i))
	}
	e.Write([]byte("END"))
	e.SetScrollOffset(e.ScrollInfo().MaxOffset / 2)
	for _, size := range [][2]uint16{{10, 4}, {7, 4}, {18, 6}, {9, 3}, {12, 5}} {
		before := e.ScrollInfo()
		mustResize(t, e, size[0], size[1], 0, 0)
		after := e.ScrollInfo()
		if after.Rows != int(size[1]) {
			t.Errorf("%v: rows = %d", size, after.Rows)
		}
		if want := min(before.OffsetFromBottom, after.MaxOffset); after.OffsetFromBottom != want || want == 0 {
			t.Errorf("%v: offset %d, want %d > 0", size, after.OffsetFromBottom, want)
		}
		if strings.TrimSpace(visibleText(t, e)) == "" {
			t.Errorf("%v: viewport is blank", size)
		}
	}
}

func TestDeepScrollbackResizeKeepsUnicodeAndLinks(t *testing.T) {
	e := newEmulator(t, 20, 5)
	var in strings.Builder
	in.WriteString("\x1b]8;;https://example.com\x1b\\FIRST 🇧🇷\x1b]8;;\x1b\\\r\n")
	// Fewer lines than herdr: the scrollback limit here is 10 MB, not 100 MB.
	for i := range 20_000 {
		fmt.Fprintf(&in, "%05d 👨‍👩‍👧\r\n", i)
	}
	e.Write([]byte(in.String()))
	for _, cols := range []uint16{20, 10} {
		mustResize(t, e, cols, 5, 8, 16)
		e.ScrollBy(-100_000)
		if got := e.ScrollInfo(); got.OffsetFromBottom != got.MaxOffset {
			t.Fatalf("%d cols: not at the top: %+v", cols, got)
		}
		s := screen(t, e)
		if line := lineText(s.Lines[0]); !strings.HasPrefix(line, "FIRST 🇧🇷") {
			t.Errorf("%d cols: first line = %q", cols, line)
		}
		if got := s.Lines[0][0].Link; got != "https://example.com" {
			t.Errorf("%d cols: link = %q", cols, got)
		}
	}
}

func TestViewportHyperlink(t *testing.T) {
	e := newEmulator(t, 20, 3)
	e.Write([]byte("\x1b]8;;https://example.com\x1b\\Link\x1b]8;;\x1b\\"))
	s := screen(t, e)
	if got := s.Lines[0][0].Link; got != "https://example.com" {
		t.Errorf("link at 0,0 = %q", got)
	}
	if got := s.Lines[0][4].Link; got != "" {
		t.Errorf("link at 4,0 = %q, want none", got)
	}
}

func TestGraphemeClustersFillOneWideCell(t *testing.T) {
	for _, g := range []string{"🇧🇷", "👨\u200d👩\u200d👧"} {
		e := newEmulator(t, 40, 2)
		e.Write([]byte(g))
		c := screen(t, e).Lines[0][0]
		if c.Text != g || c.Width != 2 {
			t.Errorf("%q: cell = %+v", g, c)
		}
	}
}

func TestSizeQueries(t *testing.T) {
	e := newEmulator(t, 80, 24)
	mustResize(t, e, 80, 24, 9, 18)
	wantReplies(t, e, "\x1b[14t\x1b[16t\x1b[18t", "\x1b[4;432;720t\x1b[6;18;9t\x1b[8;24;80t")
	mustResize(t, e, 100, 30, 10, 20)
	wantReplies(t, e, "\x1b[14t\x1b[16t\x1b[18t", "\x1b[4;600;1000t\x1b[6;20;10t\x1b[8;30;100t")
}

func TestSizeQueriesSilentWithoutPixelSize(t *testing.T) {
	e := newEmulator(t, 80, 24)
	for _, px := range [][2]uint32{{0, 0}, {0, 18}, {9, 0}} {
		mustResize(t, e, 80, 24, px[0], px[1])
		wantReplies(t, e, "\x1b[14t\x1b[16t\x1b[18t", "")
	}
}

func TestInBandSizeReports(t *testing.T) {
	e := newEmulator(t, 91, 24)
	e.Write([]byte("\x1b[?1049h"))
	if r := mustResize(t, e, 92, 24, 9, 18); len(r) != 0 {
		t.Errorf("resize without mode 2048 replied %q", r)
	}
	wantReplies(t, e, "\x1b[?2048h", "\x1b[48;24;92;432;828t")
	if r := mustResize(t, e, 100, 40, 9, 18); string(r) != "\x1b[48;40;100;720;900t" {
		t.Errorf("resize reply = %q", r)
	}
}

func TestNoGlyphProtocol(t *testing.T) {
	wantReplies(t, newEmulator(t, 20, 5), "\x1b_25a1;s\x1b\\", "")
}

func TestCursorPositionReport(t *testing.T) {
	wantReplies(t, newEmulator(t, 20, 5), "\x1b[6n", "\x1b[1;1R")
}

func xtgettcap(capHex, value string) string {
	if value == "" {
		return "\x1bP1+r" + capHex + "\x1b\\"
	}
	return fmt.Sprintf("\x1bP1+r%s=%X\x1b\\", capHex, value)
}

func TestXTGETTCAPTruecolor(t *testing.T) {
	want := xtgettcap("5463", "") + xtgettcap("524742", "8") +
		xtgettcap("73657472676266", `\E[38:2:%p1%d:%p2%d:%p3%dm`) +
		xtgettcap("73657472676262", `\E[48:2:%p1%d:%p2%d:%p3%dm`)
	wantReplies(t, newEmulator(t, 20, 5), "\x1bP+q5463;524742;73657472676266;73657472676262\x1b\\", want)
}

func TestRepliesFollowStreamOrder(t *testing.T) {
	e := newEmulator(t, 20, 5)
	da := string(e.Write([]byte("\x1b[c")).Replies)
	if !strings.HasSuffix(da, "c") {
		t.Fatalf("device attributes reply = %q", da)
	}
	cap := xtgettcap("5463", "")
	wantReplies(t, e, "\x1b[c\x1bP+q5463\x1b\\", da+cap)
	wantReplies(t, e, "\x1bP+q5463\x1b\\\x1b[c", cap+da)

	mustTheme(t, e, Theme{Background: &RGB{0x00, 0x2b, 0x36}})
	wantReplies(t, e, "\x1bP+q5463\x1b\\\x1b]11;?\x1b\\", cap+"\x1b]11;rgb:0000/2b2b/3636\x1b\\")
}

func TestColorQueriesUseTheme(t *testing.T) {
	e := newEmulator(t, 20, 5)
	mustTheme(t, e, Theme{
		Foreground: &RGB{0x65, 0x7b, 0x83},
		Background: &RGB{0xfd, 0xf6, 0xe3},
		Palette:    map[uint8]RGB{0: {0x11, 0x22, 0x33}},
	})
	// Replies end like the query. herdr ends its own replies with ST always.
	wantReplies(t, e, "\x1b]10;?\x1b\\\x1b]11;?\x1b\\\x1b]12;?\x1b\\",
		"\x1b]10;rgb:6565/7b7b/8383\x1b\\\x1b]11;rgb:fdfd/f6f6/e3e3\x1b\\\x1b]12;rgb:6565/7b7b/8383\x1b\\")
	wantReplies(t, e, "\x1b]4;0;?\x07", "\x1b]4;0;rgb:1111/2222/3333\x07")
}

func TestColorSchemeQueriesAndUpdates(t *testing.T) {
	e := newEmulator(t, 20, 5)
	if r := e.SetColorScheme(SchemeDark); r != nil {
		t.Errorf("update without mode 2031: %q", r)
	}
	wantReplies(t, e, "\x1b[?996n", "\x1b[?997;1n")
	e.Write([]byte("\x1b[?2031h"))
	if r := e.SetColorScheme(SchemeDark); r != nil {
		t.Errorf("unchanged scheme replied %q", r)
	}
	if r := e.SetColorScheme(SchemeLight); string(r) != "\x1b[?997;2n" {
		t.Errorf("light update = %q", r)
	}
	if r := e.SetColorScheme(SchemeUnknown); r != nil {
		t.Errorf("unknown update = %q", r)
	}
	wantReplies(t, e, "\x1b[?996n", "")
	if r := e.SetColorScheme(SchemeDark); string(r) != "\x1b[?997;1n" {
		t.Errorf("dark update = %q", r)
	}
	e.Write([]byte("\x1bc"))
	if r := e.SetColorScheme(SchemeLight); r != nil {
		t.Errorf("update after reset = %q", r)
	}
}

func TestDirectoryEvents(t *testing.T) {
	e := newEmulator(t, 80, 24)
	if ev := e.Write([]byte("\x1b]7;file:///tmp/herdr%20")).Events; len(ev) != 0 {
		t.Fatalf("partial sequence produced %v", ev)
	}
	want := filepathFromSlash("/tmp/herdr repo")
	wantEvents(t, e.Write([]byte("repo\x07")).Events, Event{EventDir, want})
	wantEvents(t, e.Write([]byte("\x1b]9;9;/tmp/conemu\x1b\\\x1b]1337;CurrentDir=/tmp/iterm2\x1b\\")).Events,
		Event{EventDir, "/tmp/conemu"}, Event{EventDir, "/tmp/iterm2"})
}

func TestBellEvents(t *testing.T) {
	e := newEmulator(t, 80, 24)
	wantEvents(t, e.Write([]byte("\x07\x1b]0;title\x07\x07")).Events,
		Event{EventBell, ""}, Event{EventTitle, "title"}, Event{EventBell, ""})
	wantEvents(t, e.Write([]byte("live output")).Events)
}

func TestTitleEventsOnlyOnChange(t *testing.T) {
	e := newEmulator(t, 80, 24)
	wantEvents(t, e.Write([]byte("\x1b]0;buil")).Events)
	wantEvents(t, e.Write([]byte("ding\x07")).Events, Event{EventTitle, "building"})
	wantEvents(t, e.Write([]byte("\x1b]2;building\x07")).Events)
	wantEvents(t, e.Write([]byte("\x1b]2;done\x07")).Events, Event{EventTitle, "done"})
}

func TestClipboardWrites(t *testing.T) {
	e := newEmulator(t, 80, 24)
	out := e.Write([]byte("output\x1b]52;c;Y2xpcGJvYXJk\x07"))
	wantEvents(t, out.Events, Event{EventClipboard, "clipboard"})
	if len(out.Replies) != 0 {
		t.Errorf("replies = %q", out.Replies)
	}
	e.Write([]byte("\x1b]52;c;aGVs"))
	wantEvents(t, e.Write([]byte("bG8=\x07")).Events, Event{EventClipboard, "hello"})
	wantEvents(t, e.Write([]byte("\x1b]52;c;d29ybGQ=\x1b\\")).Events, Event{EventClipboard, "world"})
	for _, seq := range []string{"\x1b]52;c;?\x07", "\x1b]52;c;\x07", "\x1b]52;p;aGVsbG8=\x07"} {
		out := e.Write([]byte(seq))
		if len(out.Events) != 0 || len(out.Replies) != 0 {
			t.Errorf("%q: events %v, replies %q", seq, out.Events, out.Replies)
		}
	}
}

func TestClipboardSizeLimit(t *testing.T) {
	e := newEmulator(t, 80, 24)
	osc52 := func(n int) []byte {
		return []byte("\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", n))) + "\x07")
	}
	if ev := e.Write(osc52(MaxClipboardBytes)).Events; len(ev) != 1 || len(ev[0].Value) != MaxClipboardBytes {
		t.Errorf("write at the limit: %d events", len(ev))
	}
	wantEvents(t, e.Write(osc52(MaxClipboardBytes+1)).Events)
}
