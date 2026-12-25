package line

import (
	"slices"
	"strings"
)

// maxSteps is how many changes can be undone.
const maxSteps = 100

// change is what kind of change was made last. Those of one kind in a row are
// undone together, except otherChange.
type change int

const (
	otherChange change = iota
	typed
	deleted
)

type history struct {
	past, future []state
	last         change
}

// remember keeps the text before a change.
func (l *Line) remember(how change) {
	if l.Secret {
		return
	}
	// A blank ends a word, which is one step.
	if how == otherChange || how != l.last || how == typed && strings.HasSuffix(l.text[:l.cursor], " ") {
		l.past = append(l.past, l.state)
		if over := len(l.past) - maxSteps; over > 0 {
			l.past = slices.Delete(l.past, 0, over)
		}
	}
	l.future, l.last = nil, how
}

func (l *Line) undo() { l.step(&l.past, &l.future) }
func (l *Line) redo() { l.step(&l.future, &l.past) }

func (l *Line) step(from, to *[]state) {
	if n := len(*from); n > 0 {
		*to = append(*to, l.state)
		l.state, *from, l.last = (*from)[n-1], (*from)[:n-1], otherChange
	}
}
