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
func (e *Emulator) Search(needle string) []Match {
	var matches []Match
	end, endAt, ok := e.scan(needle, func() bool { return true }, func() { matches = nil },
		func(m Match) bool { matches = append(matches, m); return true })
	if !ok {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	defer end.Close()
	if e.term == nil {
		return nil
	}
	if at, held := tracked(end); held {
		for i := range matches {
			matches[i] = matches[i].up(endAt - at.Row)
		}
	}
	return matches
}

// up is the match after rows lines of the history were dropped.
func (m Match) up(rows int) Match {
	m.Start.Row, m.End.Row = max(m.Start.Row-rows, 0), max(m.End.Row-rows, 0)
	return m
}

// matcher is a needle as it is compared.
type matcher struct {
	needle string
	// plain is the needle without spaces, for the plain text of the rows.
	plain string
	fold  func(string) string
}

func newMatcher(needle string) matcher {
	fold := func(s string) string { return s }
	if !strings.ContainsFunc(needle, unicode.IsUpper) {
		fold = foldCase
	}
	needle = fold(needle)
	return matcher{needle, strings.ReplaceAll(needle, " ", ""), fold}
}

// searchRows finds the matches in rows first to last. The caller holds the lock.
func (e *Emulator) searchRows(first, last int, m matcher) []Match {
	if m.needle == "" || first > last {
		return nil
	}
	// Reading cells is slow, so only lines whose plain text can match are
	// read. Spaces are ignored here because the two texts pad differently.
	rows, err := e.plainRows(first, last)
	if err != nil {
		return nil
	}
	var matches []Match
	for from, to := first, first; from <= last; from = to + 1 {
		var b strings.Builder
		for to = from; ; to++ {
			if i := to - first; i < len(rows) {
				b.WriteString(strings.ReplaceAll(rows[i], " ", ""))
			}
			if to >= last || !e.wraps(to) {
				break
			}
		}
		if strings.Contains(m.fold(b.String()), m.plain) {
			matches = append(matches, e.searchLine(from, to, m.needle, m.fold)...)
		}
	}
	return matches
}

// plainRows returns the text of rows first to last, one string each.
func (e *Emulator) plainRows(first, last int) ([]string, error) {
	cols, _ := e.gridSize()
	start, err := e.term.GridRef(screenPoint(Pos{Row: first}))
	if err != nil {
		return nil, err
	}
	// A GridRef is only valid until the next call into the terminal.
	from := *start
	end, err := e.term.GridRef(screenPoint(Pos{Row: last, Col: cols - 1}))
	if err != nil {
		return nil, err
	}
	plain, err := e.format(libghostty.WithFormatterUnwrap(false), libghostty.WithFormatterTrim(false),
		libghostty.WithFormatterSelection(&libghostty.Selection{Start: from, End: *end}))
	return strings.Split(plain, "\n"), err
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
