package line

import (
	"sort"
	"strings"
)

// Width tells how many columns text takes.
type Width func(text string) int

// View is the part of a line that shows: the selected text and what is on both
// sides of it, and the column of the cursor.
type View struct {
	Before, Selected, After string
	Cursor                  int
}

func (v View) String() string { return v.Before + v.Selected + v.After }

// face is what shows for a character.
func (l *Line) face(cluster string) string {
	switch {
	case l.Secret:
		return "•"
	case cluster == "\n":
		return "⏎"
	case cluster == "\t":
		return " "
	}
	return cluster
}

// Show is what shows in w columns, one of them for the cursor at the end. The
// text moves only as far as it has to for the cursor to stay in sight.
func (l *Line) Show(w int, width Width) View {
	if w <= 0 {
		return View{}
	}
	clusters := graphemes(l.text)
	starts, columns := make([]int, len(clusters)+1), make([]int, len(clusters)+1)
	for i, c := range clusters {
		starts[i+1], columns[i+1] = starts[i]+len(c), columns[i]+width(l.face(c))
	}
	last := len(clusters)
	cursor := sort.SearchInts(starts, l.cursor)
	first := min(sort.SearchInts(starts, l.first), cursor)
	for first < cursor && columns[cursor]-columns[first] >= w {
		first++
	}
	for first > 0 && columns[last]-columns[first-1] < w {
		first--
	}
	l.first = starts[first]
	v := View{Cursor: columns[cursor] - columns[first]}
	from, to := l.Selection()
	var parts [3]strings.Builder
	for i := first; i < last && columns[i+1]-columns[first] <= w; i++ {
		part := 0
		switch {
		case starts[i] >= to:
			part = 2
		case starts[i] >= from:
			part = 1
		}
		parts[part].WriteString(l.face(clusters[i]))
	}
	v.Before, v.Selected, v.After = parts[0].String(), parts[1].String(), parts[2].String()
	return v
}

// Point puts the cursor at column x of what shows, which may be on either side
// of it. With extend the selection follows.
func (l *Line) Point(x int, extend bool, width Width) {
	at, cluster, in := l.under(x, width)
	if in > 0 && 2*in >= width(l.face(cluster)) { // on the right half of a wide character
		at += len(cluster)
	}
	l.goTo(at, extend)
}

// under is the character at column x of what shows, where it starts, and how
// many columns of it are before x. Behind the text there is none.
func (l *Line) under(x int, width Width) (at int, cluster string, in int) {
	at = min(l.first, len(l.text))
	if x < 0 {
		before := graphemes(l.text[:at])
		for i := len(before) - 1; i >= 0 && x < 0; i-- {
			x += width(l.face(before[i]))
			at -= len(before[i])
		}
		x = 0
	}
	for _, cluster := range graphemes(l.text[at:]) {
		w := width(l.face(cluster))
		if x < w {
			return at, cluster, x
		}
		at, x = at+len(cluster), x-w
	}
	return at, "", 0
}

// PointWord selects the word at column x of what shows, or the blanks or signs
// there. A secret does not tell where its words are.
func (l *Line) PointWord(x int, width Width) {
	if l.Secret {
		l.selectAll()
		return
	}
	at, _, _ := l.under(x, width)
	from, to := wordBounds(l.text, at)
	l.anchor, l.cursor, l.last = from, to, otherChange
}

// wordBounds is the run of one class in text that byte at lies in, or the last one.
func wordBounds(text string, at int) (from, to int) {
	before := -1
	for _, cluster := range graphemes(text) {
		if now := class(cluster); now != before {
			if to > at {
				break
			}
			from, before = to, now
		}
		to += len(cluster)
	}
	return from, to
}

// Word is the columns of the word or run of signs at column x of text, none beside the text or on a blank.
func Word(text string, x int, width Width) (from, to int, ok bool) {
	at, col := 0, 0
	for _, cluster := range graphemes(text) {
		if w := width(cluster); x >= col && x < col+w {
			if class(cluster) == 0 {
				break
			}
			a, b := wordBounds(text, at)
			return width(text[:a]), width(text[:b]), true
		} else {
			col += w
		}
		at += len(cluster)
	}
	return 0, 0, false
}
