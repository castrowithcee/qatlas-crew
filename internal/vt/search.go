package vt

import (
	"sort"
	"strings"
	"unicode"

	"go.mitchellh.com/libghostty"
)

// Match is one search hit, from its first to its last cell.
type Match struct {
	Start, End Pos
}

// Search finds needle literally in the active screen and its scrollback,
// oldest match first. Case matters only if needle has an upper case letter.
// Matches run across soft wraps but not across line breaks.
//
// The library's own search folds ASCII only, hence this one.
//
// shortcut: a needle found on most lines reads most cells one by one while the
// lock is held. Read rows in bulk if searching a full scrollback is too slow.
func (e *Emulator) Search(needle string) []Match {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.search(needle)
}

func (e *Emulator) search(needle string) []Match {
	if needle == "" {
		return nil
	}
	fold := func(s string) string { return s }
	if !strings.ContainsFunc(needle, unicode.IsUpper) {
		fold = foldCase
	}
	needle = fold(needle)
	// Reading cells is slow, so only lines whose plain text can match are
	// read. Spaces are ignored here because the two texts pad differently.
	plain, err := e.format(libghostty.WithFormatterUnwrap(false), libghostty.WithFormatterTrim(false))
	if err != nil {
		return nil
	}
	rows := strings.Split(plain, "\n")
	want := strings.ReplaceAll(needle, " ", "")
	_, total := e.gridSize()
	var matches []Match
	for first, last := 0, 0; first < total; first = last + 1 {
		var b strings.Builder
		for last = first; ; last++ {
			if last < len(rows) {
				b.WriteString(strings.ReplaceAll(rows[last], " ", ""))
			}
			if last+1 >= total || !e.wraps(last) {
				break
			}
		}
		if strings.Contains(fold(b.String()), want) {
			matches = append(matches, e.searchLine(first, last, needle, fold)...)
		}
	}
	return matches
}

func foldCase(s string) string {
	return strings.Map(func(r rune) rune { return unicode.ToLower(unicode.ToUpper(r)) }, s)
}

// span is where one glyph lies in the text of its line.
type span struct {
	from, to   int
	start, end Pos
}

// searchLine matches the logical line in rows first to last.
func (e *Emulator) searchLine(first, last int, needle string, fold func(string) string) []Match {
	var b strings.Builder
	var spans []span
	for y := first; y <= last; y++ {
		row, err := e.row(y)
		if err != nil {
			return nil
		}
		for _, g := range row.glyphs {
			if g.spacer {
				continue
			}
			from := b.Len()
			b.WriteString(fold(g.text))
			spans = append(spans, span{from, b.Len(), Pos{y, g.col}, Pos{y, g.col + g.width - 1}})
		}
	}
	text := strings.TrimRight(b.String(), " ")
	var matches []Match
	for at := 0; ; {
		i := strings.Index(text[at:], needle)
		if i < 0 {
			return matches
		}
		from, to := at+i, at+i+len(needle)
		s := sort.Search(len(spans), func(n int) bool { return spans[n].from >= from })
		t := sort.Search(len(spans), func(n int) bool { return spans[n].to >= to })
		// A hit must not start or end inside a grapheme.
		if s < len(spans) && spans[s].from == from && t < len(spans) && spans[t].to == to {
			matches = append(matches, Match{spans[s].start, spans[t].end})
			at = to
		} else {
			at = from + 1
		}
	}
}
