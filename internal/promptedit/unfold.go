package promptedit

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Agents show a long paste as a block that only says how long it is: Claude
// Code 2.1.358 counts the line breaks and numbers its blocks, Codex 0.180.0
// counts the characters and numbers only those of the same length. Both count
// CRLF and CR as one LF.
var (
	claudeBlock = regexp.MustCompile(`\[Pasted text #(?P<nr>\d+)(?: \+(?P<size>\d+) lines?)?\]`)
	codexBlock  = regexp.MustCompile(`\[Pasted Content (?P<size>\d+) chars\](?: #(?P<nr>\d+))?`)
)

const (
	// Claude Code folds a paste with more characters or line breaks than this,
	// Codex only longer ones.
	foldUnits = 800
	foldLines = 2
)

// Normalized returns pasted text as the agents count it.
func Normalized(text string) string {
	return strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
}

// Folds reports whether an agent may show the normalized text as a block.
func Folds(text string) bool {
	return strings.Count(text, "\n") > foldLines || len(utf16.Encode([]rune(text))) > foldUnits
}

// size is what a block says about text.
func size(kind Kind, text string) int {
	if kind == Codex {
		return utf8.RuneCountInString(text)
	}
	return strings.Count(text, "\n")
}

type block struct{ from, to, size, nr int }

func blocks(kind Kind, text string) []block {
	re := claudeBlock
	if kind == Codex {
		re = codexBlock
	}
	var out []block
	for _, m := range re.FindAllStringSubmatchIndex(text, -1) {
		number := func(name string, missing int) int {
			i := 2 * re.SubexpIndex(name)
			if m[i] < 0 {
				return missing
			}
			n, err := strconv.Atoi(text[m[i]:m[i+1]])
			if err != nil {
				return -1
			}
			return n
		}
		out = append(out, block{m[0], m[1], number("size", 0), number("nr", 1)})
	}
	return out
}

// unfold replaces the blocks in text by what was pasted, given in the order of
// pasting, "" for a text that was not kept. It does so only if there is no
// doubt: of every length as many pastes as blocks, in the order of their
// numbers. A deleted block therefore makes its length ambiguous.
func unfold(kind Kind, text string, pasted []string) (string, bool) {
	found := blocks(kind, text)
	if len(found) == 0 || slices.Contains(pasted, "") || folded.MatchString(without(text, found)) {
		return "", false // an image or another block, or a paste of unknown length
	}
	with, ok := assign(kind, found, pasted)
	if !ok {
		return "", false
	}
	var out strings.Builder
	at := 0
	for i, b := range found {
		out.WriteString(text[at:b.from] + Clean(pasted[with[i]]))
		at = b.to
	}
	out.WriteString(text[at:])
	return out.String(), true
}

func without(text string, found []block) string {
	var rest strings.Builder
	at := 0
	for _, b := range found {
		rest.WriteString(text[at:b.from])
		at = b.to
	}
	rest.WriteString(text[at:])
	return rest.String()
}

// assign returns for every block the index of its paste.
func assign(kind Kind, found []block, pasted []string) ([]int, bool) {
	order := make([]int, len(found))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int { return cmp.Compare(found[a].nr, found[b].nr) })
	left, count := map[int][]int{}, map[int]int{}
	for i, p := range pasted {
		n := size(kind, p)
		left[n] = append(left[n], i)
	}
	for _, b := range found {
		count[b.size]++
	}
	for n, blocks := range count {
		if len(left[n]) != blocks {
			return nil, false
		}
	}
	with := make([]int, len(found))
	seen := map[[2]int]bool{}
	last := -1
	for _, i := range order {
		b := found[i]
		if seen[[2]int{b.size, b.nr}] {
			return nil, false // a copied block
		}
		seen[[2]int{b.size, b.nr}] = true
		with[i], left[b.size] = left[b.size][0], left[b.size][1:]
		// Claude Code numbers all pastes in one row.
		if kind == Claude && with[i] < last {
			return nil, false
		}
		last = with[i]
	}
	return with, true
}
