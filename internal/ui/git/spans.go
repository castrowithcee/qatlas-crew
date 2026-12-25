package git

import (
	"regexp"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// span is a part of a line in one style.
type span struct {
	text  string
	style uv.Style
}

func spansWidth(spans []span) (n int) {
	for _, s := range spans {
		n += lipgloss.Width(s.text)
	}
	return n
}

// render draws spans in at most width cells.
func render(styles tui.Styles, spans []span, width int) string {
	var b strings.Builder
	cut := spansWidth(spans) > width
	if cut {
		width--
	}
	for _, s := range spans {
		text := tui.Clip(s.text, width)
		width -= lipgloss.Width(text)
		if cut && text != s.text {
			if width >= 0 {
				text += styles.Glyph(tui.GlyphEllipsis)
			}
			b.WriteString(s.style.Styled(text))
			break
		}
		b.WriteString(s.style.Styled(text))
	}
	return b.String()
}

// spanRow is row for a line of several styles, which are those of a selected
// line already if it is one.
func (a *Area) spanRow(g *page, spans []span, selected, focused bool) {
	width := max(g.width-2, 0)
	if !selected {
		g.lines = append(g.lines, "  "+render(a.styles, spans, width))
		return
	}
	line := slices.Clone(spans)
	if focused {
		for i := range line {
			line[i].style.Attrs |= uv.AttrBold
		}
	}
	rest := strings.Repeat(" ", max(width-spansWidth(spans), 0))
	g.lines = append(g.lines, look.Row("  ", min(g.width, 2), focused)+render(a.styles, line, width)+look.Row(rest, 0, focused))
}

var issueNumber = regexp.MustCompile(`#[0-9]+\b`)

// subjectSpans are those of an escaped part of the subject of c.
func subjectSpans(subject string, merge bool, st look.CommitStyles) (all []span) {
	plain := st.Text
	if merge {
		plain = st.Merge
	}
	at := 0
	for _, m := range issueNumber.FindAllStringIndex(subject, -1) {
		all = append(all, span{subject[at:m[0]], plain}, span{subject[m[0]:m[1]], st.Number})
		at = m[1]
	}
	return append(all, span{subject[at:], plain})
}

// refSpans are the fields for the branches and tags on c. The branch that is
// checked out is bold.
func refSpans(c api.GitCommit, st look.CommitStyles) (all []span) {
	if c.Refs == "" {
		return nil
	}
	for ref := range strings.SplitSeq(c.Refs, ", ") {
		style := st.Branch
		name, head := strings.CutPrefix(ref, "HEAD -> ")
		if tag, ok := strings.CutPrefix(name, "tag: "); ok {
			style = st.Tag
			if !st.Colorless {
				name = tag
			}
		} else if slices.Contains(c.Remotes, name) || strings.HasPrefix(name, "refs/") {
			style = st.Remote
		}
		if head || name == "HEAD" {
			style.Attrs |= uv.AttrBold
		}
		all = append(all, span{" " + tui.Escape(name) + " ", style})
	}
	return all
}
