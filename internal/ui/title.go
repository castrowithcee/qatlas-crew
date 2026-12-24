package ui

import (
	"cmp"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/config"
)

const maxTitle = 200 // characters

// The terminal keeps its title on a stack while qcrew sets its own. One without the stack ignores both.
var (
	saveTitle    = ansi.WindowOp(22, 2)
	restoreTitle = ansi.WindowOp(23, 2)
)

// windowTitle is what the terminal was told. The renderer clears the title when a view has none, so set stays
// after the terminal got its own title back.
type windowTitle struct {
	set  string
	back bool // the terminal shows its own
}

func (m *Model) noteTitle() {
	if !m.dirty {
		return
	}
	t := &m.title
	switch title := m.wantedTitle(); {
	case title != "":
		if t.back && title == t.set { // which the renderer takes for shown
			m.later = append(m.later, tea.Raw(ansi.SetWindowTitle(title)))
		}
		t.set, t.back = title, false
	case t.set != "" && !t.back:
		m.later = append(m.later, tea.Raw(restoreTitle+saveTitle))
		t.back = true
	}
}

// wantedTitle is the title of the window of the terminal, "" to leave it alone.
func (m *Model) wantedTitle() string {
	title := m.client.WindowTitle() // a script's wins over the settings
	if title == "" {
		if m.side.WindowTitle == nil {
			return ""
		}
		var err error
		if title, err = config.ExpandTitle(m.side.WindowTitle(), m.titleValue); err != nil {
			return ""
		}
	}
	title = strings.TrimSpace(clean(title, false))
	if r := []rune(title); len(r) > maxTitle {
		title = strings.TrimSpace(string(r[:maxTitle]))
	}
	return title
}

func (m *Model) titleValue(placeholder string) string {
	sp, tab := m.client.Tab()
	if placeholder == config.TitleHostname {
		if sp != nil {
			return cmp.Or(sp.Host, m.hostname)
		}
		return m.hostname
	}
	if tab == nil {
		return ""
	}
	focused := m.client.Focused()
	switch placeholder {
	case config.TitleWorkspace:
		return sp.Name
	case config.TitleTab:
		return TabName(sp, tab)
	case config.TitlePane:
		if p := tab.Pane(focused); p != nil {
			return p.Name
		}
	case config.TitleTerminal:
		return withoutActivity(m.client.Pane(focused).Title)
	}
	return ""
}

// withoutActivity drops the sign some programs animate at the start of their title.
func withoutActivity(title string) string {
	title = strings.TrimSpace(title)
	first, size := utf8.DecodeRuneInString(title)
	if (first < '\u2800' || first > '\u28ff') && !strings.ContainsRune("·✢✳✶✻✽◐◓◑◒", first) {
		return title
	}
	rest := title[size:]
	if next, _ := utf8.DecodeRuneInString(rest); rest != "" && !unicode.IsSpace(next) {
		return title
	}
	return strings.TrimSpace(rest)
}
