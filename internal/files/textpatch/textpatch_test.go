package textpatch

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func lines(n int) string {
	var out strings.Builder
	for i := range n {
		fmt.Fprintf(&out, "line %d of the text, ä 😀\r\n", i)
	}
	return out.String()
}

func TestDiff(t *testing.T) {
	text := lines(20_000)
	same := strings.Repeat("the same line again\n", 20_000)
	half := len(text) / 2
	for name, c := range map[string]struct {
		was, now string
		most     int // bytes that travel
	}{
		"nothing":         {text, text, 0},
		"from empty":      {"", text, len(text)},
		"to empty":        {text, "", 0},
		"one letter":      {text, text[:half] + "x" + text[half:], 1},
		"both ends":       {text, "a" + text[:half] + text[half+5:] + "z", 2},
		"many places":     {text, strings.ReplaceAll(text, "line 19", "row 19"), 1111 * 2 * block},
		"part of a rune":  {"ä", "å", 1},
		"repeated lines":  {same, same[:20] + "new\n" + same[20:60] + same[80:], 2 * block},
		"everywhere":      {text, strings.ReplaceAll(text, "e", "E"), len(text)},
		"moved":           {text, text[half:] + text[:half], len(text)/2 + 2*block},
		"one long line":   {strings.Repeat("0123456789", 100_000), "x" + strings.Repeat("0123456789", 100_000) + "y", 2},
		"short and short": {"abc", "axc", 1},
	} {
		edits, added := Diff(c.was, c.now)
		got, err := Apply(c.was, edits, added, len(c.now))
		if err != nil || got != c.now {
			t.Errorf("%s: made another text: %v", name, err)
		}
		if len(added) > c.most || len(edits) > api.MaxTextEdits {
			t.Errorf("%s: %d edits with %d bytes, want at most %d", name, len(edits), len(added), c.most)
		}
	}
}

func TestDiffOfAnyTexts(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 300 {
		letters := 1 + r.IntN(4) // few letters repeat themselves a lot
		some := func(n int) string {
			b := make([]byte, n)
			for i := range b {
				b[i] = 'a' + byte(r.IntN(letters))
			}
			return string(b)
		}
		was := some(r.IntN(20_000))
		now := was
		for range r.IntN(8) {
			from := r.IntN(len(now) + 1)
			to := from + r.IntN(len(now)-from+1)/(1+r.IntN(50))
			now = now[:from] + some(r.IntN(3000)) + now[to:]
		}
		edits, added := Diff(was, now)
		if got, err := Apply(was, edits, added, len(now)); err != nil || got != now {
			t.Fatalf("%d to %d bytes with %d edits: %v", len(was), len(now), len(edits), err)
		}
	}
}

func TestApplyRefuses(t *testing.T) {
	const big = int(^uint(0) >> 1)
	for name, c := range map[string]struct {
		edits []api.TextEdit
		added string
		most  int
	}{
		"before the start": {[]api.TextEdit{{At: -1}}, "", 9},
		"after the end":    {[]api.TextEdit{{At: 4}}, "", 9},
		"too much dropped": {[]api.TextEdit{{At: 2, Drop: 2}}, "", 9},
		"less than none":   {[]api.TextEdit{{Drop: -1}}, "", 9},
		"overflow":         {[]api.TextEdit{{At: 1, Drop: big}}, "", 9},
		"out of order":     {[]api.TextEdit{{At: 2}, {At: 1}}, "", 9},
		"twice the same":   {[]api.TextEdit{{At: 0, Drop: 2}, {At: 1, Drop: 1}}, "", 9},
		"missing bytes":    {[]api.TextEdit{{Add: 2}}, "x", 9},
		"less than no add": {[]api.TextEdit{{Add: -1}}, "x", 9},
		"bytes left over":  {nil, "x", 9},
		"too long":         {[]api.TextEdit{{Add: 1}}, "x", 3},
	} {
		if got, err := Apply("abc", c.edits, c.added, c.most); !errors.Is(err, ErrUnfit) {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}
