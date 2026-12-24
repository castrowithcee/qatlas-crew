package vt

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.mitchellh.com/libghostty"
)

const testLimit = 8 << 20

// program is what a full screen agent leaves behind: modes, title, directory
// and an alternate screen in front of a main one with scrollback.
func program(alternate bool) string {
	var b strings.Builder
	for i := range 200 {
		fmt.Fprintf(&b, "\x1b[3%dmline %d\x1b[0m\r\n", i%8, i)
	}
	b.WriteString("\x1b]2;the title\x07\x1b]7;file:///work/dir\x07\x1b[?2004h\x1b[?1h\x1b[?1003h\x1b[?1006h\x1b[?25l$ ")
	if alternate {
		b.WriteString("\x1b[?1049h\x1b[2J\x1b[3;5Hin \x1b[1mfront")
	}
	return b.String() + "\x1b[>5u"
}

func save(t *testing.T, e *Emulator, limit int) []byte {
	t.Helper()
	s, err := e.Save()
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Encode(limit)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func restore(t *testing.T, state []byte) (*Emulator, []Event) {
	t.Helper()
	e, events, err := Restore(state)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return e, events
}

// checkSame compares what users and programs notice.
func checkSame(t *testing.T, got, want *Emulator) {
	t.Helper()
	if g, w := screen(t, got), screen(t, want); !reflect.DeepEqual(g, w) {
		t.Errorf("the screen differs:\n%v\nwant\n%v", g, w)
	}
	if g, w := got.Modes(), want.Modes(); g != w {
		t.Errorf("modes %+v, want %+v", g, w)
	}
	if g, w := got.ScrollInfo(), want.ScrollInfo(); g != w {
		t.Errorf("scrollback %+v, want %+v", g, w)
	}
	for what, query := range map[string]string{"keyboard": "\x1b[?u", "cursor": "\x1b[6n", "terminfo": "\x1bP+q544e\x1b\\"} {
		g, w := got.Write([]byte(query)).Replies, want.Write([]byte(query)).Replies
		if len(w) == 0 || string(g) != string(w) {
			t.Errorf("%s: reply %q, want %q", what, g, w)
		}
	}
}

func TestSaveAndRestore(t *testing.T) {
	for _, alternate := range []bool{false, true} {
		e := newEmulator(t, 40, 10)
		e.Write([]byte(program(alternate)))
		r, events := restore(t, save(t, e, testLimit))
		want := []Event{{EventTitle, "the title"}, {EventDir, filepath.FromSlash("/work/dir")}}
		if !slices.Equal(events, want) {
			t.Errorf("events %v, want %v", events, want)
		}
		checkSame(t, r, e)
		// Both go on alike, back on the main screen too.
		for _, next := range []string{" more", "\x1b[?1049l", "\x1b[Kend\r\n\x1b[?2027$p"} {
			e.Write([]byte(next))
			out := r.Write([]byte(next))
			if len(out.Events) > 0 {
				t.Errorf("after %q: events %v", next, out.Events)
			}
			checkSame(t, r, e)
		}
		if out := r.Write([]byte("\x1b]2;the title\x07\a")); len(out.Events) != 1 || out.Events[0].Kind != EventBell {
			t.Errorf("events %v, want only the bell", out.Events)
		}
	}
}

// Without the snapshot the screen in view, its scrollback and the modes
// remain.
func TestRestoreFromOutput(t *testing.T) {
	for _, alternate := range []bool{false, true} {
		e := newEmulator(t, 40, 10)
		e.Write([]byte(program(alternate)))
		s, err := e.Save()
		if err != nil {
			t.Fatal(err)
		}
		s.Snapshot = []byte("another format")
		state, err := s.Encode(testLimit)
		if err != nil {
			t.Fatal(err)
		}
		r, _ := restore(t, state)
		checkSame(t, r, e)
		if title, _ := r.term.Title(); title != "the title" {
			t.Errorf("title %q", title)
		}
	}
}

func TestSaveKeepsAModeTheProgramSwitchedOff(t *testing.T) {
	e := newEmulator(t, 20, 5)
	e.Write([]byte("\x1b[?2027l"))
	r, _ := restore(t, save(t, e, testLimit))
	if on, err := r.term.Mode(libghostty.ModeGraphemeCluster); err != nil || on {
		t.Errorf("grapheme clusters: %v, %v", on, err)
	}
	r.Write([]byte("\x1bc"))
	if on, err := r.term.Mode(libghostty.ModeGraphemeCluster); err != nil || !on {
		t.Errorf("grapheme clusters after a reset: %v, %v", on, err)
	}
}

func TestSaveLimits(t *testing.T) {
	e := newEmulator(t, 40, 10)
	e.Write([]byte(program(false)))
	full := save(t, e, testLimit)
	if small := save(t, e, len(full)-1); len(small) >= len(full) {
		t.Errorf("%d bytes, not below %d", len(small), len(full))
	}
	s, err := e.Save()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Encode(10); !errors.Is(err, errTooLarge) {
		t.Errorf("a tiny limit: %v", err)
	}
	for _, part := range []string{"\x1b[3", "1m", "\xc3", "\xa4"} {
		e.Write([]byte(part))
		_, err := e.Save()
		if unfinished := part == "\x1b[3" || part == "\xc3"; errors.Is(err, ErrUnfinished) != unfinished {
			t.Errorf("after %q: %v", part, err)
		}
	}
	if _, _, err := Restore([]byte("nonsense")); err == nil {
		t.Error("nonsense was restored")
	}
}

func TestRestoreLimitsTheScrollback(t *testing.T) {
	const lines = 100
	e, _, err := Restore(save(t, newEmulator(t, 40, 10), testLimit), lines)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	want, err := New(40, 10, lines)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(want.Close)
	out := []byte(strings.Repeat("line\r\n", 5000))
	e.Write(out)
	want.Write(out)
	if g, w := e.ScrollInfo(), want.ScrollInfo(); g != w {
		t.Errorf("scrollback %+v, want %+v", g, w)
	}
}

// Without a usable snapshot the host's palette must not turn into the program's.
func TestRestoredScreenFollowsTheHostsColors(t *testing.T) {
	e, err := New(20, 5)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if err := e.SetTheme(Theme{
		Foreground: &RGB{10, 10, 10}, Background: &RGB{11, 11, 11}, Palette: map[uint8]RGB{1: {1, 1, 1}},
	}); err != nil {
		t.Fatal(err)
	}
	e.Write([]byte("\x1b]4;2;rgb:02/02/02\x07\x1b]11;rgb:21/21/21\x07\x1b]12;rgb:22/22/22\x07"))
	saved, err := e.Save()
	if err != nil {
		t.Fatal(err)
	}
	saved.Snapshot = nil
	r, err := saved.emulator(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := r.SetTheme(Theme{
		Foreground: &RGB{0x30, 0x30, 0x30}, Background: &RGB{0x31, 0x31, 0x31}, Cursor: &RGB{0x32, 0x32, 0x32},
		Palette: map[uint8]RGB{1: {3, 3, 3}, 2: {4, 4, 4}},
	}); err != nil {
		t.Fatal(err)
	}
	ask := "\x1b]4;1;?\x07\x1b]4;2;?\x07\x1b]10;?\x07\x1b]11;?\x07\x1b]12;?\x07"
	want := "\x1b]4;1;rgb:0303/0303/0303\x07\x1b]4;2;rgb:0202/0202/0202\x07" +
		"\x1b]10;rgb:3030/3030/3030\x07\x1b]11;rgb:2121/2121/2121\x07\x1b]12;rgb:2222/2222/2222\x07"
	if got := r.Write([]byte(ask)).Replies; string(got) != want {
		t.Errorf("colors %q, want %q", got, want)
	}
	// The foreground stayed the host's, and one the program sets is its own too.
	r.Write([]byte("\x1b]10;rgb:20/20/20\x07"))
	if saved, err = r.Save(); err != nil {
		t.Fatal(err)
	}
	saved.Snapshot = nil
	again, err := saved.emulator(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	want = "\x1b]10;rgb:2020/2020/2020\x07"
	if got := again.Write([]byte("\x1b]10;?\x07")).Replies; string(got) != want {
		t.Errorf("foreground %q, want %q", got, want)
	}
}
