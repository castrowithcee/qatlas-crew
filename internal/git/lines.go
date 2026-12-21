package git

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// Pick names lines of a Diff: the number of the hunk and then that of the line in it. Lines of both sides count for
// nothing.
type Pick map[[2]int]bool

// The reasons MoveLines refuses.
var (
	// ErrStale means that the file or what is staged of it is not as in the diff any more.
	ErrStale = errors.New("the file has changed since")
	// ErrNoLines is a change that has no lines to choose from.
	ErrNoLines = errors.New("only the whole file can be staged")
	// ErrFiltered is a file that a text filter of the repository converts, so its lines are not those git would keep.
	ErrFiltered = errors.New("a text filter converts this file")
)

// HasLines reports whether single lines of c can be staged, or taken back where staged is set.
func (c Change) HasLines(staged bool) bool {
	kind := c.Tree
	if staged {
		kind = c.Index
	}
	return !c.Unmerged && !c.Submodule && (c.Untracked || kind == Modified || kind == Deleted || staged && (kind == Added || kind == Renamed || kind == Copied))
}

// MoveLines stages the picked lines of shown, a diff of c, or takes them back where staged is set. Only the index
// changes, never the working tree, and only where the diff is still the same.
func MoveLines(ctx context.Context, root string, c Change, staged bool, shown Diff, pick Pick) error {
	if !c.HasLines(staged) || shown.Binary || shown.Cut {
		return ErrNoLines
	}
	now, err := Compare(ctx, root, c, staged)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(now, shown) {
		return ErrStale
	}
	if !staged {
		if err := noFilter(ctx, root, c.Path); err != nil {
			return err
		}
	}
	p := patchOf(c, staged, shown, pick)
	switch {
	case p.empty:
		return nil
	case p.whole && staged:
		return Unstage(ctx, root, []Change{c})
	case p.whole:
		return Stage(ctx, root, []Change{c})
	}
	return alter(ctx, root, strings.NewReader(p.text), "apply", "--cached", "--whitespace=nowarn", "--no-ignore-whitespace", "-")
}

// noFilter refuses a file that a text filter converts. The diff is made without it, and git add is not.
func noFilter(ctx context.Context, root, name string) error {
	out, err := run(ctx, root, nil, "check-attr", "-z", "filter", "--", name)
	if err != nil {
		return err
	}
	if f := strings.Split(out, "\x00"); len(f) > 2 && f[2] != "unspecified" && f[2] != "unset" {
		return ErrFiltered
	}
	return nil
}

// patch changes the index by some lines of a diff.
type patch struct {
	text string
	// empty says that no line was picked, and whole that the file goes as a whole, so that no empty one stays.
	empty, whole bool
}

// patchOf writes the patch from what the index holds to what it shall hold. Taking lines back swaps the sides of the
// diff. A line that is not picked stays as the index has it.
func patchOf(c Change, staged bool, d Diff, pick Pick) patch {
	gone := byte('-')
	if staged {
		gone = '+'
	}
	var body strings.Builder
	some, all, shift := false, true, 0
	for i, h := range d.Hunks {
		lines, picked, whole := linesOf(h, gone, func(j int) bool { return pick[[2]int{i, j}] })
		all = all && whole
		if picked {
			some = true
			at := h.OldStart
			if staged {
				at = h.NewStart
			}
			shift += writeHunk(&body, settleEnd(lines), at, shift)
		}
	}
	makes, ends := c.Untracked, c.Tree == Deleted
	mode := d.NewMode
	if staged {
		makes, ends, mode = c.Index == Deleted, c.Index == Added || c.Index == Copied, d.OldMode
	}
	name := quoted("a/"+c.Path) + " " + quoted("b/"+c.Path)
	head := "diff --git " + name + "\n"
	if makes {
		head += "new file mode " + mode + "\n--- /dev/null\n"
	} else {
		head += "--- " + quoted("a/"+c.Path) + "\n"
	}
	return patch{text: head + "+++ " + quoted("b/"+c.Path) + "\n" + body.String(), empty: !some, whole: some && all && ends}
}

// linesOf are the lines of a patch for a hunk in which the index has those with the sign gone. some says that one is
// picked, and all that every one is.
func linesOf(h Hunk, gone byte, pick func(int) bool) (out []Line, some, all bool) {
	all = true
	for j, l := range h.Lines {
		switch {
		case l.Sign == ' ':
		case !pick(j):
			all = false
			if l.Sign != gone {
				continue
			}
			l.Sign = ' '
		case l.Sign == gone:
			l.Sign, some = '-', true
		default:
			l.Sign, some = '+', true
		}
		out = append(out, l)
	}
	return out, some, all
}

// settleEnd keeps the mark for a missing line break only on the last line of each side. Where the index ends without
// one and lines follow now, that line gets its break.
func settleEnd(lines []Line) []Line {
	last := -1
	for i, l := range lines {
		if l.Sign != '-' {
			last = i
		}
	}
	var out []Line
	for i, l := range lines {
		switch {
		case !l.NoBreak || l.Sign == '-' || i == last:
			out = append(out, l)
		case l.Sign == '+':
			l.NoBreak = false
			out = append(out, l)
		default:
			out = append(out, Line{Sign: '-', Text: l.Text, NoBreak: true}, Line{Sign: '+', Text: l.Text})
		}
	}
	return out
}

// writeHunk writes the lines as a hunk that begins at the line at of the index, and returns by how much it moves the
// lines behind it. shift is what the hunks before have moved.
func writeHunk(out *strings.Builder, lines []Line, at, shift int) int {
	old, now := 0, 0
	for _, l := range lines {
		if l.Sign != '+' {
			old++
		}
		if l.Sign != '-' {
			now++
		}
	}
	to := at + shift
	// A side without lines names the line before it.
	if old == 0 && now > 0 {
		to++
	} else if now == 0 && old > 0 {
		to--
	}
	fmt.Fprintf(out, "@@ -%d,%d +%d,%d @@\n", at, old, to, now)
	for _, l := range lines {
		out.WriteString(string(l.Sign) + l.Text + "\n")
		if l.NoBreak {
			out.WriteString("\\ No newline at end of file\n")
		}
	}
	return now - old
}

// quoted writes a path as git does in a patch. A plain name stays as it is.
func quoted(name string) string {
	plain := func(b byte) bool {
		return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || strings.IndexByte("/._-+", b) >= 0
	}
	var out strings.Builder
	same := true
	for i := range len(name) {
		switch b := name[i]; {
		case plain(b):
			out.WriteByte(b)
		default:
			same = false
			fmt.Fprintf(&out, `\%03o`, b)
		}
	}
	if same {
		return name
	}
	return `"` + out.String() + `"`
}
