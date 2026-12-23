package overview

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
)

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
