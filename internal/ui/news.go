package ui

import (
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/news"
)

const (
	whatsNew  = "What's new"
	newsWidth = 72

	// newsMost and newsLineMost bound a news file, which can be foreign text.
	newsMost     = 300
	newsLineMost = 500
)

func shortVersion(v string) string { return strings.TrimPrefix(clean(v, false), "v") }

func newsTitle(version string) string { return "Qatlas Crew " + shortVersion(version) }

// newsLines are the lines of a window about releases. Of their markup only headings and lists count, everything
// else shows as written.
func newsLines(releases []news.Release) []string {
	var out []string
	for _, r := range releases {
		if len(releases) > 1 {
			if len(out) > 0 {
				out = append(out, "")
			}
			out = append(out, outstand("Version "+shortVersion(r.Version)))
		}
		for _, line := range r.Lines {
			out = append(out, newsLine(line))
			if len(out) >= newsMost {
				return append(out, "...")
			}
		}
	}
	return out
}

func newsLine(line string) string {
	if runes := []rune(line); len(runes) > newsLineMost {
		line = string(runes[:newsLineMost]) + "..."
	}
	line = clean(line, false) // which also takes away the signs of what stands out
	if heading, ok := strings.CutPrefix(line, "### "); ok {
		return outstand(heading)
	}
	if item, ok := strings.CutPrefix(line, "- "); ok {
		return "· " + item
	}
	return line
}

// ownNews are the releases this program brought to the user, or else its own.
func (s *Sidebar) ownNews() []news.Release {
	all := news.Parse(s.Updates.Own)
	if out := news.Between(all, s.Updates.since, s.Updates.Running); len(out) > 0 {
		return out
	}
	return news.Between(all, "", s.Updates.Running)
}

// greetNews shows once after an update what is new. It waits for the size of the terminal, as welcome does.
func (m *Model) greetNews() {
	u := m.side.Updates
	if u == nil || u.Seen == nil {
		return
	}
	seen := u.Seen
	u.Seen = nil
	since, due := seen()
	u.since = since
	if due && len(news.Between(news.Parse(u.Own), since, u.Running)) > 0 {
		m.showOwnNews()
	}
}

// showOwnNews is the window about the version that runs.
func (m *Model) showOwnNews() {
	u := m.side.Updates
	lines := newsLines(m.side.ownNews())
	if len(lines) == 0 {
		lines = []string{"There are no notes for this version."}
	}
	m.show(&dialog{
		title: newsTitle(u.Running), aside: "this is your version", width: newsWidth, lines: lines,
		buttons: []string{"esc Close"}, under: m.pop,
	})
}
