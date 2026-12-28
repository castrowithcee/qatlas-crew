package ui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The search of the settings over all sections. Its matches stand in place of the section, changed there.

const searchHint = "Search all settings"

// searchRoom is the height of the content from which the search field has its frame.
const searchRoom = 12

func (p *settingsPage) searching() bool { return strings.TrimSpace(p.query.String()) != "" }

// layoutSearch puts the search field on top of in and returns what is left.
func (p *settingsPage) layoutSearch(in Rect, l *settingsLayout) Rect {
	height, gap := 1, 0
	if in.Height >= searchRoom {
		height, gap = look.SearchHeight, 1
	}
	l.search = Rect{in.X, in.Y, in.Width, min(height, in.Height)}
	used := min(height+gap, in.Height)
	in.Y, in.Height = in.Y+used, in.Height-used
	return in
}

func (p *settingsPage) focusSearch(m *Model) {
	p.inSearch, p.editing, p.list, p.picking = true, "", "", false
	if p.inSources {
		p.focusSources(m, false)
	}
	m.relayout()
}

// search takes what the query now matches. It is kept until the query changes, so that a match stays while its value
// is changed.
func (p *settingsPage) search(m *Model) {
	words := strings.Fields(strings.ToLower(p.query.String()))
	holds := func(text string) bool {
		text = strings.ToLower(text)
		return !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) })
	}
	p.hits = map[string]bool{}
	for _, s := range settingsSections {
		if s.load == nil {
			for _, it := range s.items(m, p) {
				if holds(searchText(s.name, it)) {
					p.hits[s.name+"/"+it.label] = true
				}
			}
		}
		if s.find != "" && holds(s.name+" "+s.find) {
			p.hits[s.name] = true
		}
	}
	p.at, p.first, p.editing, p.note = 0, 0, "", ""
	m.relayout()
}

// searchText is what the search looks through for an item: its section, name, explanation and values.
func searchText(section string, it settingsItem) string {
	text := []string{section, it.label, it.hint, it.state}
	for _, c := range it.controls {
		text = append(text, c.label)
		if c.kind == switchControl {
			text = append(text, "on off")
		}
		for _, choice := range c.choices {
			text = append(text, choice.label)
		}
	}
	return strings.Join(text, "\n")
}

// found are the matches of the search under the names of their sections. A section with content of its own that
// matches has a button that opens it.
func (p *settingsPage) found(m *Model) []settingsItem {
	var out []settingsItem
	for i, s := range settingsSections {
		var rows []settingsItem
		if s.load == nil {
			for _, it := range s.items(m, p) {
				if p.hits[s.name+"/"+it.label] {
					rows = append(rows, it)
				}
			}
		}
		if p.hits[s.name] {
			rows = append(rows, settingsItem{controls: []settingsControl{{label: "Open " + s.name,
				run: func(m *Model, p *settingsPage) { p.show(m, i) }}}})
		}
		if len(rows) > 0 {
			out = append(append(out, settingsItem{label: s.name, head: true}), rows...)
		}
	}
	if out == nil {
		out = []settingsItem{{hint: "No setting matches.\nEsc clears the search."}}
	}
	return out
}

// escape clears the search first and closes afterwards.
func (p *settingsPage) escape(m *Model) {
	switch {
	case p.picking:
		p.picking = false
		m.relayout()
	case !p.searching() && p.keys.filtered():
		p.keys.query, p.keys.found, p.first = "", "", 0
		m.relayout()
	case p.query.String() != "":
		p.query = renaming{}
		p.search(m)
	default:
		m.closePopup()
	}
}

// searchTakes gives the key to the search field, which ctrl+f reaches from anywhere, and reports whether it did.
func (p *settingsPage) searchTakes(m *Model, k tea.Key) bool {
	switch {
	case k.Mod == tea.ModCtrl && k.Code == 'f':
		p.focusSearch(m)
	case p.inSearch:
		p.searchKey(m, k)
	default:
		return false
	}
	return true
}

// searchKey takes a key while the search field has the keyboard.
func (p *settingsPage) searchKey(m *Model, k tea.Key) {
	switch k.Code {
	case tea.KeyEscape:
		p.escape(m)
	case tea.KeyEnter, tea.KeyKpEnter, tea.KeyDown, tea.KeyKpDown, tea.KeyTab:
		p.inSearch = false
		p.focus(m, 0)
	default:
		was := p.query.String()
		p.query.Key(k, ownClipboard{m})
		if p.query.String() != was {
			p.search(m)
		} else {
			m.relayout()
		}
	}
}

// searchGesture puts the cursor into the search field and selects there.
func (p *settingsPage) searchGesture(m *Model, g Gesture) {
	r := p.layout(m).search
	x, _, _ := look.SearchText(m.iconStyles(), r.Width, r.Height)
	switch {
	case clicked(g):
		p.focusSearch(m)
		LineGesture(&p.query.Line, g, x, m.method.StringWidth)
	case p.inSearch:
		LineGesture(&p.query.Line, g, x, m.method.StringWidth)
	}
	m.relayout()
}

func (p *settingsPage) drawSearch(m *Model, c *canvas, l settingsLayout) *tea.Cursor {
	r := l.search
	if r.Width <= 0 || r.Height <= 0 {
		return nil
	}
	rows, x, y := look.SearchBox(m.iconStyles(), &p.query.Line, searchHint, r.Width, r.Height, p.inSearch)
	drawStyled(c, r, strings.Join(rows, "\n"))
	m.markIcons(c, r, look.IconNames()...)
	if !p.inSearch || x >= r.Width {
		return nil
	}
	return tea.NewCursor(r.X+x, r.Y+y)
}
