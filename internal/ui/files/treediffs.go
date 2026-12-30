package files

import (
	"bytes"
	"strings"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-crew/internal/ui/diffview"
)

// diffOf is the diff of two files that were read, or why there is none.
func diffOf(name string, left, right []byte) (diffview.Diff, string) {
	for _, data := range [][]byte{left, right} {
		if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
			return diffview.Diff{}, "Not shown: " + name + " is not a text file."
		}
	}
	d := diffview.Diff{Name: name, Hunks: hunksOf(diffLines(splitLines(left), splitLines(right)))}
	if len(d.Hunks) == 0 {
		return d, "The files have the same content."
	}
	return d, ""
}

// splitLines keeps the line breaks, which tell apart a last line without one.
func splitLines(data []byte) []string {
	lines := strings.SplitAfter(string(data), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// hunksOf are the differences with the equal lines around them.
func hunksOf(all []diffLine) (out []diffview.Hunk) {
	old, now := make([]int, len(all)+1), make([]int, len(all)+1) // lines of each side before line i
	for i, l := range all {
		old[i+1], now[i+1] = old[i], now[i]
		if l.sign != '+' {
			old[i+1]++
		}
		if l.sign != '-' {
			now[i+1]++
		}
	}
	for i := 0; i < len(all); i++ {
		if all[i].sign == ' ' {
			continue
		}
		from, end := max(i-around, 0), i+1
		for j := end; j < len(all) && j <= end+2*around; j++ {
			if all[j].sign != ' ' {
				end = j + 1
			}
		}
		to := min(end+around, len(all))
		h := diffview.Hunk{OldStart: old[from] + 1, OldLines: old[to] - old[from], NewStart: now[from] + 1, NewLines: now[to] - now[from]}
		for _, l := range all[from:to] {
			text, broken := strings.CutSuffix(l.text, "\n")
			h.Lines = append(h.Lines, diffview.Line{Sign: l.sign, Text: strings.TrimSuffix(text, "\r"), NoBreak: !broken})
		}
		out, i = append(out, h), to-1
	}
	return out
}
