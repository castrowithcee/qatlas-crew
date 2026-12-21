package agent

import (
	"fmt"
	"strings"
	"sync"
	"unicode"
)

// Go's regexp knows \s, \w and \d only for ASCII, the Rust regex crate that
// defines the rule files knows them for Unicode. These tables carry the Rust
// definitions: White_Space, Alphabetic + Mark + Nd + Pc + Join_Control, Nd.

type span struct{ lo, hi rune }

func isSpaceRune(r rune) bool { return unicode.Is(unicode.White_Space, r) }

func isAlphabetic(r rune) bool {
	return unicode.IsLetter(r) || unicode.Is(unicode.Nl, r) ||
		unicode.Is(unicode.Other_Alphabetic, r) ||
		unicode.Is(unicode.Other_Lowercase, r) || unicode.Is(unicode.Other_Uppercase, r)
}

func isWordRune(r rune) bool {
	if r < 0 {
		return false
	}
	return isAlphabetic(r) || unicode.IsMark(r) || unicode.Is(unicode.Nd, r) ||
		unicode.Is(unicode.Pc, r) || unicode.Is(unicode.Join_Control, r)
}

// scan collects the runes for which in is true into sorted spans.
func scan(in func(rune) bool) []span {
	var out []span
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if r >= 0xD800 && r <= 0xDFFF || !in(r) {
			continue
		}
		if n := len(out); n > 0 && out[n-1].hi == r-1 {
			out[n-1].hi = r
		} else {
			out = append(out, span{r, r})
		}
	}
	return out
}

func complement(in []span) []span {
	var out []span
	next := rune(0)
	for _, s := range in {
		if s.lo > next {
			out = append(out, span{next, s.lo - 1})
		}
		next = s.hi + 1
	}
	if next <= unicode.MaxRune {
		out = append(out, span{next, unicode.MaxRune})
	}
	return out
}

// classBody renders spans as the inside of a Go character class.
func classBody(in []span) string {
	var b strings.Builder
	for _, s := range in {
		if s.lo == s.hi {
			fmt.Fprintf(&b, `\x{%x}`, s.lo)
		} else {
			fmt.Fprintf(&b, `\x{%x}-\x{%x}`, s.lo, s.hi)
		}
	}
	return b.String()
}

var (
	spaceSpans = sync.OnceValue(func() []span { return scan(isSpaceRune) })
	alphaSpans = sync.OnceValue(func() []span { return scan(isAlphabetic) })
	wordSpans  = sync.OnceValue(func() []span { return scan(isWordRune) })
)

// shorthand maps a Rust class escape (s, w, d, p{Alphabetic} and their
// negations) to its spans. ok is false for any other escape.
func shorthand(name string) (in []span, ok bool) {
	switch name {
	case "s":
		return spaceSpans(), true
	case "S":
		return complement(spaceSpans()), true
	case "w":
		return wordSpans(), true
	case "W":
		return complement(wordSpans()), true
	case "pAlphabetic":
		return alphaSpans(), true
	case "PAlphabetic":
		return complement(alphaSpans()), true
	}
	return nil, false
}
