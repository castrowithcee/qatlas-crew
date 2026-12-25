package ui

import (
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/news"
)

const (
	whatsNew  = "What's new"
	newsWidth = 72
	allNews   = "All changes on GitHub ↗"

	// newsMost and newsLineMost bound a news file, which can be foreign text.
	newsMost     = 300
	newsLineMost = 500
)

func shortVersion(v string) string { return strings.TrimPrefix(clean(v, false), "v") }

// newsWindow is the window about releases, which ends with the way to all of them.
func newsWindow(aside string, lines []string) *dialog {
	lines = append(lines, "", linkMark+allNews)
	return &dialog{title: whatsNew, aside: aside, width: newsWidth, lines: lines, link: news.ReleasesURL}
}

// newsText collects the lines of a window about releases.
type newsText struct {
	out, fixed []string
	fixes      bool // the lines are under "Fixed", whose items make one paragraph
}

func (t *newsText) flush() {
	if len(t.fixed) > 0 {
		t.out = append(t.out, strings.Join(t.fixed, " "))
		t.fixed = nil
	}
}

func (t *newsText) gap() {
	t.flush()
	if len(t.out) > 0 && t.out[len(t.out)-1] != "" {
		t.out = append(t.out, "")
	}
}

// add takes a line of a news file. Of its markup only headings and lists count, everything else shows as written.
func (t *newsText) add(line string) {
	if runes := []rune(line); len(runes) > newsLineMost {
		line = string(runes[:newsLineMost]) + "..."
	}
	line = clean(line, false) // which also takes away the signs of what stands out
	heading, isHeading := strings.CutPrefix(line, "### ")
	item, isItem := strings.CutPrefix(line, "- ")
	switch {
	case isHeading:
		t.gap()
		if t.fixes = heading == "Fixed"; t.fixes {
			t.out = append(t.out, "Also better", ruleMark)
		} else {
			t.out = append(t.out, outstand(heading), ruleMark)
		}
	case line == "":
	case isItem && t.fixes:
		t.fixed = append(t.fixed, item)
	case isItem:
		t.out = append(t.out, "· "+item)
	default:
		t.out = append(t.out, line)
	}
}

// newsLines are the lines of a window about releases.
func newsLines(releases []news.Release) []string {
	var t newsText
	for _, r := range releases {
		t.fixes = false
		if len(releases) > 1 {
			t.gap()
			t.out = append(t.out, outstand("Version "+shortVersion(r.Version)))
		}
		for _, line := range r.Lines {
			t.add(line)
			if len(t.out)+len(t.fixed) >= newsMost {
				t.flush()
				return append(t.out, "...")
			}
		}
		t.flush()
	}
	return t.out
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
	d := newsWindow(shortVersion(u.Running), lines)
	d.under = m.pop
	m.show(d)
}
