package ui

import (
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const (
	demoEvery = 1900 * time.Millisecond
	// demoHeight is the height of the terminal below which the demonstration would leave no room for the keys.
	demoHeight = 22
	demoWidth  = 28
	demoFrames = 3
)

// keyDemo shows in pictures how an action is found, on the page of keys that list is.
type keyDemo struct {
	list  *searchList
	frame int
}

type demoMsg struct{ demo *keyDemo }

// fire shows the next picture while the page it belongs to is open.
func (msg demoMsg) fire(m *Model) {
	if m.pop != msg.demo.list {
		return
	}
	msg.demo.frame = (msg.demo.frame + 1) % demoFrames
	m.dirty = true
	m.tickDemo(msg.demo)
}

func (m *Model) tickDemo(d *keyDemo) {
	m.later = append(m.later, m.after(demoEvery, func(time.Time) tea.Msg { return demoMsg{d} }))
}

// demoRows are picture frame of the demonstration and the blank line below it.
func (m *Model) demoRows(frame int) []listRow {
	accent := look.Current().Accent
	cursor := span{" ", uv.Style{Attrs: uv.AttrReverse}}
	line := func(text string, style uv.Style, more ...span) []span {
		used := m.method.StringWidth(text)
		for _, s := range more {
			used += m.method.StringWidth(s.text)
		}
		out := append([]span{{text: "│ "}, {text, style}}, more...)
		return append(out, span{text: strings.Repeat(" ", max(demoWidth-used-1, 0)) + "│"})
	}
	popup := func(rows ...[]span) [][]span {
		out := [][]span{{{text: "┌ Actions " + strings.Repeat("─", demoWidth-len("Actions ")-1) + "┐"}}}
		out = append(out, rows...)
		return append(out, []span{{text: "└" + strings.Repeat("─", demoWidth) + "┘"}})
	}
	var caption []span
	var picture [][]span
	switch frame {
	case 0:
		caption = []span{{text: "Press "}, {m.actionsKeys()[0], accent}}
		picture = popup(line("", uv.Style{}, cursor), line("Edit prompt", uv.Style{}), line("Split right", uv.Style{}))
	case 1:
		caption = []span{{text: "Type the first letters, "}, {"sr", accent}}
		picture = popup(line("sr", uv.Style{}, cursor), line("Split right", accent), line("", uv.Style{}))
	default:
		caption = []span{{text: "Press "}, {"enter", accent}}
		picture = [][]span{
			{{text: "┌ claude ──────┐┌ shell ───────┐"}},
			{{text: "│ ● Checked    ││ $ "}, cursor, {text: "          │"}},
			{{text: "│ the totals   ││              │"}},
			{{text: "│              ││              │"}},
			{{text: "└──────────────┘└──────────────┘"}},
		}
	}
	number := span{strconv.Itoa(frame+1) + "/" + strconv.Itoa(demoFrames) + "  ", look.Current().Quiet}
	out := []listRow{{spans: append([]span{{text: " "}, number}, caption...)}}
	for _, p := range picture {
		out = append(out, listRow{spans: append([]span{{text: " "}}, p...)})
	}
	return append(out, listRow{})
}
