package ui

import (
	"fmt"
	"slices"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
)

// splitAnswers holds an answer of every kind of query.
var splitAnswers = map[string]struct{ query, answer string }{
	"foreground":         {"\x1b]10;?\a", "\x1b]10;rgb:ffff/ffff/ffff\a"},
	"background":         {"\x1b]11;?\a", "\x1b]11;rgb:1e1e/1e1e/2e2e\x1b\\"},
	"cursor color":       {"\x1b]12;?\a", "\x1b]12;rgb:ffff/0000/0000\a"},
	"palette":            {"\x1b]4;255;?\a", "\x1b]4;255;rgb:eeee/eeee/eeee\a"},
	"scheme":             {"\x1b[?996n", "\x1b[?997;1n"},
	"synchronized":       {"\x1b[?2026$p", "\x1b[?2026;2$y"},
	"pixel mouse":        {"\x1b[?1016$p", "\x1b[?1016;2$y"},
	"keyboard":           {"\x1b[?u", "\x1b[?1u"},
	"attributes":         {"\x1b[c", "\x1b[?62;22;52c"},
	"cell size":          {"\x1b[16t", "\x1b[6;20;10t"},
	"window pixels":      {"\x1b[14t", "\x1b[4;600;1000t"},
	"window cells":       {"\x1b[18t", "\x1b[8;30;100t"},
	"version":            {"\x1b[>0q", "\x1bP>|ghostty 1.1.0\x1b\\"},
	"capability":         {"\x1bP+q5463\x1b\\", "\x1bP1+r5463\x1b\\"},
	"kitty graphics":     {"\x1b_Gi=31,a=q;AAAA\x1b\\", "\x1b_Gi=31;OK\x1b\\"},
	"cursor position":    {"\x1b[6n", "\x1b[12;40R"},
	"program status":     {"\x1b]7501;?\a", "\x1b]7501;?;1\x1b\\"},
	"eight bit term end": {"\x1b[>0q", "\x1bP>|x\x9c"},
}

type fakeHold struct {
	*answerHold
	at  time.Time
	out []byte
}

func newFakeHold(query string) *fakeHold {
	f := &fakeHold{at: time.Unix(1000, 0)}
	asked := &queries{}
	asked.sent([]byte(query), f.at)
	f.answerHold = newAnswerHold(asked)
	f.now = func() time.Time { return f.at }
	return f
}

func (f *fakeHold) read(s string) { f.out = append(f.out, f.feed([]byte(s))...) }

// pause passes time as the input of the program does, which waits for what
// goes on if nothing follows.
func (f *fakeHold) pause(d time.Duration) {
	f.at = f.at.Add(d)
	if f.keyLike() && !f.at.Before(f.deadline()) {
		f.out = append(f.out, f.expire()...)
	}
}

// keysIn are the keys that the reader of Bubble Tea makes of b.
func keysIn(b []byte) (keys []string) {
	var decoder uv.EventDecoder
	for len(b) > 0 {
		n, event := decoder.Decode(b)
		if k, ok := event.(uv.KeyPressEvent); ok {
			keys = append(keys, k.String())
		}
		b = b[n:]
	}
	return keys
}

func TestSplitAnswersMakeNoKeys(t *testing.T) {
	for name, tt := range splitAnswers {
		for _, pause := range []time.Duration{60 * time.Millisecond, 500 * time.Millisecond} {
			t.Run(fmt.Sprintf("%s %v", name, pause), func(t *testing.T) {
				for i := 1; i < len(tt.answer); i++ {
					f := newFakeHold(tt.query)
					f.read("a" + tt.answer[:i])
					f.pause(pause)
					f.read(tt.answer[i:] + "b")
					if string(f.out) != "a"+tt.answer+"b" || len(f.held) != 0 {
						t.Fatalf("parted at %d: %q", i, f.out)
					}
					if got := keysIn(f.out); !slices.Equal(got, keysIn([]byte("a"+tt.answer+"b"))) {
						t.Fatalf("parted at %d: %q", i, got)
					}
				}
				// One byte at a time.
				f := newFakeHold(tt.query)
				for _, c := range []byte(tt.answer) {
					f.read(string([]byte{c}))
					f.pause(pause / 10)
				}
				if string(f.out) != tt.answer {
					t.Fatalf("byte by byte: %q", f.out)
				}
			})
		}
	}
}

func TestAnswerWithoutEndIsDropped(t *testing.T) {
	for name, tt := range splitAnswers {
		t.Run(name, func(t *testing.T) {
			for i := 3; i < len(tt.answer)-1; i++ {
				f := newFakeHold(tt.query)
				f.read("a" + tt.answer[:i])
				f.pause(answerWait)
				f.read("b")
				if got := keysIn(f.out); !slices.Equal(got, []string{"a", "b"}) {
					t.Fatalf("cut at %d: %q", i, got)
				}
			}
		})
	}
}

func TestControlKeyEndsAStalledAnswer(t *testing.T) {
	f := newFakeHold("\x1b]11;?\a")
	f.read("\x1b]11;rgb:ff")
	f.read("\r")
	f.read("x")
	if string(f.out) != "\rx" {
		t.Errorf("got %q", f.out)
	}
}

func TestEscapeAndAltKeysGoOn(t *testing.T) {
	// Nothing is awaited: nothing is held.
	f := newFakeHold("")
	for _, in := range []string{"\x1b", "\x1b[", "\x1b]", "\x1bP", "\x1b_", "\x1ba", "\x1b\x1b[A", "\x1bOA"} {
		f.out = nil
		if f.read(in); string(f.out) != in {
			t.Errorf("%q became %q", in, f.out)
		}
	}
	for in, want := range map[string]string{"\x1b": kittyEscape, "\x1b[": "\x1b[", "\x1bP": "\x1bP"} {
		f := newFakeHold("\x1b]11;?\a")
		f.read(in)
		f.pause(escWait)
		if string(f.out) != want {
			t.Errorf("%q became %q while an answer is awaited", in, f.out)
		}
	}
	// A key typed after Escape is not one with Alt.
	f = newFakeHold("\x1b]11;?\a")
	f.read("\x1b")
	f.pause(60 * time.Millisecond)
	f.read("a")
	if got := keysIn(f.out); !slices.Equal(got, []string{"esc", "a"}) {
		t.Errorf("got %q", got)
	}
}

func TestPasteStaysAsItIs(t *testing.T) {
	in := pasteStart + "a\x1b]11;rgb:ff\x1b[8;3" + pasteEnd + "b"
	for i := 1; i < len(in); i++ {
		f := newFakeHold("\x1b]11;?\a")
		f.read(in[:i])
		f.pause(500 * time.Millisecond)
		f.read(in[i:])
		if string(f.out) != in || f.paste {
			t.Fatalf("parted at %d: %q", i, f.out)
		}
	}
}

func TestQueriesAreAwaitedUntilAnswered(t *testing.T) {
	now := time.Unix(1000, 0)
	q := &queries{}
	q.sent([]byte("frame\x1b[1;2H\x1b[?2026h"), now)
	if q.open(now) {
		t.Error("a frame is no query")
	}
	q.sent([]byte("\x1b]10;?\a\x1b]4;1;?\a"), now)
	q.answered([]byte("\x1b[A"), now)
	q.answered([]byte("\x1b]10;rgb:0/0/0\a"), now)
	if !q.open(now) || q.open(now.Add(queryWait)) {
		t.Error("one answer is still awaited")
	}
	q.answered([]byte("\x1b]4;1;rgb:0/0/0\a"), now)
	if q.open(now) {
		t.Error("all is answered")
	}
}
