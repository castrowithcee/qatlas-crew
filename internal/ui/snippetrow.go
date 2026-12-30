package ui

import (
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	snippetNameWidth = 22
	snippetTagWidth  = 18
	sourceMost       = 14 // of the name of a source
	sourceMostNarrow = 10
	noRun            = "⚠ no run  "
	noScript         = "⚠ script not found  "
)

// listIcons are all icons in the rows of a list.
var listIcons = look.IconNames()

// kindColors tell the kinds of snippets apart, by their icons.
var kindColors = map[tui.IconName]tui.ElementColor{
	look.IconTerminal: tui.ElementTurquoise, look.IconText: tui.ElementBlue, look.IconCode: tui.ElementViolet,
}

// icon is that of its kind.
func (e snippetEntry) icon() tui.IconName {
	switch {
	case e.script():
		return look.IconCode
	case e.KindOf() == snippets.KindText:
		return look.IconText
	}
	return look.IconTerminal
}

// summary is the first line of its text and the number of further ones, such as
// "+2", or the path of a script.
func (e snippetEntry) summary() (first, further string) {
	if e.script() {
		return clean(e.ID, false), ""
	}
	lines := strings.Split(strings.TrimRight(e.Command, "\n"), "\n")
	if n := len(lines) - 1; n > 0 {
		further = "+" + strconv.Itoa(n)
	}
	return clean(lines[0], false), further
}

// sourceSpans name the source of a snippet in a column of its own, nil if there
// is only one source.
func (m *Model) sourceSpans(b snippetBook, source string, most int) (spans []span, width int) {
	if b.held == nil || len(b.held.Sources) < 2 {
		return nil, 0
	}
	for _, s := range b.held.Sources {
		width = max(width, min(m.method.StringWidth(clean(b.label(s.Name), false)), most))
	}
	name := m.method.Truncate(clean(b.label(source), false), width, "…")
	return []span{{text: "  "}, {m.pad(name, width), look.Current().Quiet}}, width + 2
}

// snippetRow is one line of icon, name, text, source and tags, in the narrow
// view a line of icon, name and tags and one of the text and the source.
func (m *Model) snippetRow(b snippetBook, e snippetEntry, width int) []listRow {
	id, bold := e.key(), uv.Style{Attrs: uv.AttrBold}
	icons := m.iconWidth()
	icon := span{" " + m.pad(m.iconStyles().Icon(e.icon()), icons), look.Current().Element(kindColors[e.icon()])}
	name := func(w int) string { return m.method.Truncate(clean(e.Name, false), max(w, 0), "…") }
	at := icons + 1 // where the name begins
	if m.narrow() {
		head := name(width - at - 1)
		used := at + m.method.StringWidth(head) + 2
		tags, links := m.tagSpans(e.Tags, used, width-used)
		source, taken := m.sourceSpans(b, e.source, sourceMostNarrow)
		text := append([]span{{text: strings.Repeat(" ", at+2)}}, m.summarySpans(b, e, width-at-2-taken)...)
		return []listRow{
			{id: id, spans: append([]span{icon, {head, bold}, {text: "  "}}, tags...), links: links},
			{id: id, tail: true, spans: append(text, source...)},
		}
	}
	source, taken := m.sourceSpans(b, e.source, sourceMost)
	text := width - at - snippetNameWidth - snippetTagWidth - 4 - taken
	tags, links := m.tagSpans(e.Tags, width-snippetTagWidth, snippetTagWidth)
	spans := []span{icon, {m.pad(name(snippetNameWidth), snippetNameWidth), bold}, {text: "  "}}
	spans = append(append(append(spans, m.summarySpans(b, e, text)...), source...), span{text: "  "})
	return []listRow{{id: id, spans: append(spans, tags...), links: links}}
}

// summarySpans fill width cells with the text of a snippet and why it cannot be
// used.
func (m *Model) summarySpans(b snippetBook, e snippetEntry, width int) []span {
	first, further := e.summary()
	mark := ""
	switch {
	case len(b.lost(e)) > 0:
		mark = noScript
	case b.problem(e) != "":
		mark = noRun
	}
	mark = m.method.Truncate(mark, max(width, 0), "")
	if further != "" {
		further = " " + further
	}
	room := max(width-m.method.StringWidth(mark+further), 0)
	first = m.method.Truncate(first, room, "…")
	pad := strings.Repeat(" ", max(room-m.method.StringWidth(first), 0))
	return []span{{mark, changedStyle()}, {first, look.Current().Quiet}, {further, look.Current().Accent}, {text: pad}}
}

// tagSpans are the tags that fit into width cells from x on, each to be clicked.
func (m *Model) tagSpans(tags []string, x, width int) (spans []span, links []rowLink) {
	for _, tag := range tags {
		text := clean(tag, false)
		if w := m.method.StringWidth(text); w == 0 || len(links) > 0 && w > width {
			continue
		}
		if text = m.method.Truncate(text, max(width, 0), "…"); text == "" {
			break
		}
		w := m.method.StringWidth(text)
		spans = append(spans, span{text, look.Current().Element(tui.ElementSecondary)}, span{text: "  "})
		links = append(links, rowLink{x: x, width: w, name: tag})
		x, width = x+w+2, width-w-2
	}
	return spans, links
}
