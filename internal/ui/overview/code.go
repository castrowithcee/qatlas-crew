package overview

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// shownLanguages is how many languages are named at most, the others are summed up.
const shownLanguages = 3

// codeLine is the line about the code of a repository, with as many languages as fit into width.
func codeLine(r *row, width int) string {
	switch c := r.code; {
	case r.codeErr:
		return "lines could not be counted"
	case c == nil:
		return "counting…"
	default:
		n := shownLanguages
		text := codeText(c, n)
		for n > 0 && ansi.StringWidth(text) > width {
			n--
			text = codeText(c, n)
		}
		return text
	}
}

// codeText names the lines and the n largest languages of c.
func codeText(c *api.OverviewCode, n int) string {
	text := short(c.Lines) + " lines"
	if c.Lines == 1 {
		text = "1 line"
	}
	if c.Incomplete {
		text += " (incomplete)"
	}
	if n == 0 || len(c.Languages) == 0 {
		return text
	}
	var names []string
	var lines []int
	rest := c.Lines
	for _, l := range c.Languages[:min(n, len(c.Languages))] {
		names = append(names, l.Name)
		lines = append(lines, l.Lines)
		rest -= l.Lines
	}
	if rest > 0 {
		names, lines = append(names, "other"), append(lines, rest)
	}
	parts := []string{text}
	for i, p := range percents(lines) {
		share := strconv.Itoa(p) + "%"
		if p == 0 {
			share = "<1%"
		}
		parts = append(parts, names[i]+" "+share)
	}
	return strings.Join(parts, " · ")
}

// percents shares 100 among lines: each gets its whole percent, what is left goes to the largest remainders.
func percents(lines []int) []int {
	total := 0
	for _, n := range lines {
		total += n
	}
	out, order, left := make([]int, len(lines)), make([]int, len(lines)), 100
	for i, n := range lines {
		out[i], order[i] = n*100/total, i
		left -= out[i]
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(lines[b]*100%total, lines[a]*100%total) })
	for _, i := range order[:left] {
		out[i]++
	}
	return out
}

// short is a number in few characters.
func short(n int) string {
	switch {
	case n < 1000:
		return strconv.Itoa(n)
	case n < 999_950:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	}
	return fmt.Sprintf("%.1fM", float64(n)/1e6)
}
