package diffview

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// comparedBytes is the longest line in which the change is looked for.
	comparedBytes = 2000
	// comparedCells bounds the words of two lines times each other.
	comparedCells = 40_000
)

// span is a part of a line in bytes.
type span struct{ start, end int }

// words are the parts of a line that its counterpart does not have. They are
// only looked for when the line is drawn.
func (v *View) words(hunk, j int) []span {
	other := v.at[hunk][j].partner
	if other < 0 {
		return nil
	}
	if out, ok := v.changes[Pick{hunk, j}]; ok {
		return out
	}
	v.compared++
	lines := v.diff.Hunks[hunk].Lines
	a, b := compare(strings.TrimSuffix(lines[j].Text, "\r"), strings.TrimSuffix(lines[other].Text, "\r"))
	v.changes[Pick{hunk, j}], v.changes[Pick{hunk, other}] = a, b
	return a
}

// compare returns what differs between two lines, word by word. Nothing is
// marked in lines that have nothing but space in common.
func compare(a, b string) (inA, inB []span) {
	if len(a) > comparedBytes || len(b) > comparedBytes {
		return nil, nil
	}
	x, y := tokens(a), tokens(b)
	head, tail := 0, 0
	for head < len(x) && head < len(y) && x[head] == y[head] {
		head++
	}
	for tail < len(x)-head && tail < len(y)-head && x[len(x)-1-tail] == y[len(y)-1-tail] {
		tail++
	}
	keptX, keptY := make([]bool, len(x)), make([]bool, len(y))
	for i := range head {
		keptX[i], keptY[i] = true, true
	}
	for i := range tail {
		keptX[len(x)-1-i], keptY[len(y)-1-i] = true, true
	}
	common(x[head:len(x)-tail], y[head:len(y)-tail], keptX[head:], keptY[head:])
	for i, t := range x {
		if keptX[i] && strings.TrimSpace(t) != "" {
			return changedSpans(x, keptX), changedSpans(y, keptY)
		}
	}
	return nil, nil
}

// common marks a longest common subsequence of the words, where they are few
// enough.
func common(x, y []string, keptX, keptY []bool) {
	if len(x)*len(y) > comparedCells {
		return
	}
	w := len(y) + 1
	longest := make([]int, (len(x)+1)*w)
	for i := len(x) - 1; i >= 0; i-- {
		for j := len(y) - 1; j >= 0; j-- {
			if x[i] == y[j] {
				longest[i*w+j] = longest[(i+1)*w+j+1] + 1
			} else {
				longest[i*w+j] = max(longest[(i+1)*w+j], longest[i*w+j+1])
			}
		}
	}
	for i, j := 0, 0; i < len(x) && j < len(y); {
		switch {
		case x[i] == y[j]:
			keptX[i], keptY[j] = true, true
			i, j = i+1, j+1
		case longest[(i+1)*w+j] >= longest[i*w+j+1]:
			i++
		default:
			j++
		}
	}
}

// tokens splits a line into names, runs of space and single other characters.
func tokens(line string) (out []string) {
	kind := func(r rune) int {
		switch {
		case r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
			return 1
		case unicode.IsSpace(r):
			return 2
		}
		return 0
	}
	for i := 0; i < len(line); {
		r, n := utf8.DecodeRuneInString(line[i:])
		j, k := i+n, kind(r)
		for k != 0 && j < len(line) {
			r, n = utf8.DecodeRuneInString(line[j:])
			if kind(r) != k {
				break
			}
			j += n
		}
		out = append(out, line[i:j])
		i = j
	}
	return out
}

// changedSpans joins the neighboring words that are not kept.
func changedSpans(words []string, kept []bool) (out []span) {
	at := 0
	for i, t := range words {
		if !kept[i] {
			if n := len(out); n > 0 && out[n-1].end == at {
				out[n-1].end += len(t)
			} else {
				out = append(out, span{at, at + len(t)})
			}
		}
		at += len(t)
	}
	return out
}
