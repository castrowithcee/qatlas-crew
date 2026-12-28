package look

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// The search fields that a part of the kit draws itself are flat, with magnifier and hint. FrameSearch puts the frame
// of SearchBox around them.

// kitRoom is the height of a part of the kit from which its search field has a frame, which costs it fewer rows
// than one of Crew.
const kitRoom = 8

// SearchFields finds the rows of the search fields in the targets of a drawn part of rows lines: at are those with
// text, n is the number of rows they take with the lines below them. No rows mean no search field.
type SearchFields func(targets []tui.Target, rows int) (at []int, n int)

// FrameSearch is what draw gives for width by height cells, with a frame around its search fields. draw is called
// with the room that is left, and last with the whole width.
func FrameSearch(styles tui.Styles, width, height int, fields SearchFields,
	draw func(width, height int) (string, []tui.Target)) (string, []tui.Target) {
	view, targets := draw(width, height)
	at, n := fields(targets, strings.Count(view, "\n")+1)
	if len(at) == 0 || height < kitRoom {
		return view, targets
	}
	room := height - (len(at) + 2 - n) // the box stands in place of n rows
	narrow, inner := draw(width-4, room)
	narrowAt, _ := fields(inner, strings.Count(narrow, "\n")+1)
	view, targets = draw(width, room)
	lines, small := strings.Split(view, "\n"), strings.Split(narrow, "\n")
	at, n = fields(targets, len(lines))
	if len(at) == 0 || len(narrowAt) != len(at) {
		return draw(width, height)
	}
	rows := make([]string, len(at))
	for i, y := range narrowAt {
		rows[i] = small[y]
	}
	first := at[0]
	box := Framed(styles, tui.StyleActive, width, rows)
	out := slices.Concat(lines[:first], box, lines[min(first+n, len(lines)):])
	for len(out) < height {
		out = append(out, "")
	}
	targets = around(targets, first, n, len(box)-n)
	return strings.Join(out[:height], "\n"), append(targets, boxed(inner, narrowAt, first, width)...)
}

// around moves the targets outside of the n rows from first on by the shift that the frame takes.
func around(targets []tui.Target, first, n, shift int) []tui.Target {
	out := targets[:0]
	for _, t := range targets {
		switch r := &t.Rect; {
		case r.Y >= first && r.Y+r.Height <= first+n:
			continue
		case r.Y >= first+n:
			r.Y += shift
		case r.Y+r.Height > first:
			r.Height += shift
		}
		out = append(out, t)
	}
	return out
}

// boxed are the targets of the field rows at, moved into the box that starts in row first. A target of a whole row
// takes the frame beside it too.
func boxed(targets []tui.Target, at []int, first, width int) (out []tui.Target) {
	for _, t := range targets {
		i := slices.Index(at, t.Rect.Y)
		if i < 0 || t.Rect.Height > 2 {
			continue
		}
		if t.Rect.X > 0 {
			t.Rect.X, t.Rect.Y, t.Rect.Height = t.Rect.X+2, first+1+i, 1
			out = append(out, t)
			continue
		}
		t.Rect.Y, t.Rect.Width, t.Rect.Height = first+1+i, width, 1
		if i == 0 {
			t.Rect.Y, t.Rect.Height = first, 2
		}
		if i == len(at)-1 {
			t.Rect.Height++
		}
		out = append(out, t)
	}
	return out
}

// ListSearch is the search field of a list or a file browser of the kit.
func ListSearch(targets []tui.Target, _ int) ([]int, int) {
	for _, t := range targets {
		if t.Action == tui.ActionSearch && t.Item == "" && t.Zone == tui.ZoneRows {
			return []int{t.Rect.Y}, t.Rect.Height
		}
	}
	return nil, 0
}

// ViewSearch is the search field of a text view that is being searched, its last rows.
func ViewSearch(v *tui.TextView) SearchFields {
	return func(_ []tui.Target, rows int) ([]int, int) {
		if !v.Searching() || rows < 2 {
			return nil, 0
		}
		return []int{rows - 2}, 2
	}
}

// FrameEditor is FrameSearch for an editor, which is drawn height rows high.
func FrameEditor(styles tui.Styles, e *tui.Editor, width, height int) (string, []tui.Target) {
	return FrameSearch(styles, width, height, EditorSearch, func(w, h int) (string, []tui.Target) {
		return e.View(styles, w, h)
	})
}

// EditorSearch are the search and replace fields of an editor, whose items begin with a zero byte.
func EditorSearch(targets []tui.Target, _ int) (at []int, n int) {
	for _, t := range targets {
		if t.Item == "\x00f" || t.Item == "\x00r" {
			at, n = append(at, t.Rect.Y), n+t.Rect.Height
		}
	}
	return at, n
}
