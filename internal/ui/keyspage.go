package ui

import (
	"slices"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	// keyColumnsFrom is the width from which the groups stand in two columns, keyGap between them.
	keyColumnsFrom = 76
	keyGap         = 4
)

func (m *Model) showKeys() {
	demo := &keyDemo{}
	demo.list = &searchList{title: "Keys", hint: "Search key or action",
		rows: func(m *Model, words []string, _, width int) []listRow { return m.keyRows(demo, words, width) }}
	m.show(demo.list)
	m.tickDemo(demo)
}

// keyRows are the lines of the page that hold all words, below their headings.
func (m *Model) keyRows(demo *keyDemo, words []string, width int) []listRow {
	helps := slices.DeleteFunc(m.keyHelps(), func(h keyHelp) bool {
		return !holdsAll(h.group+" "+h.keys+" "+h.text, words)
	})
	var out []listRow
	if len(words) == 0 && m.height >= demoHeight {
		out = m.demoRows(demo.frame)
	}
	column := max(width-2, 1)
	if width >= keyColumnsFrom {
		column = (width - 2 - keyGap) / 2
	}
	var groups [][][]span
	for len(helps) > 0 {
		n := 1
		for n < len(helps) && helps[n].group == helps[0].group {
			n++
		}
		groups = append(groups, m.keyGroup(helps[:n], column))
		helps = helps[n:]
	}
	if width < keyColumnsFrom {
		for _, line := range slices.Concat(groups...) {
			out = append(out, listRow{spans: append([]span{{text: " "}}, line...)})
		}
		return out
	}
	return append(out, m.twoColumns(groups, column)...)
}

// twoColumns sets the groups side by side, in their order, as even as they allow.
func (m *Model) twoColumns(groups [][][]span, column int) []listRow {
	total, left, split, best := len(slices.Concat(groups...)), 0, 0, -1
	for i, g := range groups {
		left += len(g)
		if tall := max(left, total-left); best < 0 || tall < best {
			best, split = tall, i+1
		}
	}
	first, second := slices.Concat(groups[:split]...), slices.Concat(groups[split:]...)
	var out []listRow
	for i := range max(len(first), len(second)) {
		spans, used, split := []span{{text: " "}}, 0, 1+column+keyGap
		if i < len(first) {
			spans = append(spans, first[i]...)
			for _, s := range first[i] {
				used += m.method.StringWidth(s.text)
			}
		}
		if i < len(second) {
			spans = append(spans, span{text: strings.Repeat(" ", max(column-used, 0)+keyGap)})
			spans = append(spans, second[i]...)
		}
		out = append(out, listRow{spans: spans, split: split})
	}
	return out
}

// keyGroup is the title of a group, a line below it, its keys and a blank line.
func (m *Model) keyGroup(helps []keyHelp, width int) [][]span {
	out := [][]span{
		{{helps[0].group, uv.Style{Attrs: uv.AttrBold}}},
		{{strings.Repeat("─", width), look.Current().Frame}},
	}
	for _, h := range helps {
		out = append(out, m.keyLines(h, width)...)
	}
	return append(out, nil)
}

// keyLines has the text at the left and the keys at the right. Where both do not fit in one line, the keys go below.
func (m *Model) keyLines(h keyHelp, width int) [][]span {
	right := func(keys string) span {
		return span{strings.Repeat(" ", max(width-m.method.StringWidth(keys), 0)) + keys, look.Current().Accent}
	}
	if gap := width - m.method.StringWidth(h.text) - m.method.StringWidth(h.keys); gap >= 2 {
		return [][]span{{{text: h.text + strings.Repeat(" ", gap)}, {h.keys, look.Current().Accent}}}
	}
	var out [][]span
	for _, line := range wrapped(m, h.text, width) {
		out = append(out, []span{{text: line}})
	}
	for _, line := range wrapped(m, h.keys, width) {
		out = append(out, []span{right(line)})
	}
	return out
}
