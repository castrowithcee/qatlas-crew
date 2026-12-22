package files

import "slices"

// maxDiff is the most changed lines that are searched for. Beyond it the whole
// part between the first and the last difference counts as changed.
const maxDiff = 1000

// diffLine is a line of a comparison: ' ' in both, '-' only in the first,
// '+' only in the second.
type diffLine struct {
	sign byte
	text string
}

func diffLines(from, to []string) []diffLine {
	head := 0
	for head < min(len(from), len(to)) && from[head] == to[head] {
		head++
	}
	tail := 0
	for tail < min(len(from), len(to))-head && from[len(from)-1-tail] == to[len(to)-1-tail] {
		tail++
	}
	out := marked(' ', from[:head])
	a, b := from[head:len(from)-tail], to[head:len(to)-tail]
	if middle, ok := myers(a, b); ok {
		out = append(out, middle...)
	} else {
		out = append(append(out, marked('-', a)...), marked('+', b)...)
	}
	return append(out, marked(' ', from[len(from)-tail:])...)
}

func marked(sign byte, lines []string) []diffLine {
	out := make([]diffLine, len(lines))
	for i, l := range lines {
		out[i] = diffLine{sign, l}
	}
	return out
}

// myers finds the shortest edit of a into b, if it needs at most maxDiff lines.
func myers(a, b []string) ([]diffLine, bool) {
	most := min(len(a)+len(b), maxDiff)
	v := make([]int, 2*most+3)
	at := func(k int) int { return k + most + 1 }
	var trace [][]int // of each step, the part from -d to d
	for d := 0; d <= most; d++ {
		trace = append(trace, slices.Clone(v[at(-d):at(d)+1]))
		for k := -d; k <= d; k += 2 {
			x := v[at(k-1)] + 1
			if k == -d || k != d && v[at(k-1)] < v[at(k+1)] {
				x = v[at(k+1)]
			}
			y := x - k
			for x < len(a) && y < len(b) && a[x] == b[y] {
				x, y = x+1, y+1
			}
			v[at(k)] = x
			if x >= len(a) && y >= len(b) {
				return backtrack(a, b, trace), true
			}
		}
	}
	return nil, false
}

func backtrack(a, b []string, trace [][]int) []diffLine {
	var out []diffLine
	x, y := len(a), len(b)
	for d := len(trace) - 1; d > 0; d-- {
		v, k := trace[d], x-y
		get := func(k int) int { return v[k+d] }
		down := k == -d || k != d && get(k-1) < get(k+1)
		from := k - 1
		if down {
			from = k + 1
		}
		px := get(from)
		py := px - from
		for x > px && y > py && x > 0 && y > 0 && a[x-1] == b[y-1] {
			x, y = x-1, y-1
			out = append(out, diffLine{' ', a[x]})
		}
		if down {
			y--
			out = append(out, diffLine{'+', b[y]})
		} else {
			x--
			out = append(out, diffLine{'-', a[x]})
		}
	}
	for x > 0 && y > 0 {
		x, y = x-1, y-1
		out = append(out, diffLine{' ', a[x]})
	}
	slices.Reverse(out)
	return out
}
