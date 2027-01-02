package overview

import (
	"strconv"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// largeShownMost is how many of the largest show on the page of a repository.
const (
	largeShownMost = 3
	largeLeastName = 8
)

// measure asks for what is over its limits in the repositories, one after the other. The page of a repository also
// asks for the entries it lists.
func (a *Area) measure() {
	p := a.at
	if !a.shown || a.measuring || p.large != nil || !p.known || !a.client.Can(proto.CapLargeFiles) {
		return
	}
	at := a.largeSpace(p)
	page, single := p.single()
	if !single && p.detail {
		page, single = p.opened, true
	}
	done := func() {
		a.measuring = false
		a.measure()
	}
	if single {
		a.measuring = a.client.WantLarge(at, page, true, done)
		if a.measuring || p.detail {
			return
		}
	}
	under := p.under()
	for _, repo := range p.repos {
		if !under[repo] && a.client.WantLarge(at, repo, false, done) {
			a.measuring = true
			return
		}
	}
}

// overLimit is how many files and functions of a repository are over their limits, none while that is not known.
func (a *Area) overLimit(p *place, repo string) int {
	news, ok := a.client.Large(a.largeSpace(p), repo)
	if !ok || news.Off || !a.client.Can(proto.CapLargeFiles) {
		return 0
	}
	return news.Files + news.Functions
}

// warnSign is the icon of a warning.
func (a *Area) warnSign() string {
	if sign := a.iconStyles().Icon(icons.Warning); sign != "" {
		return sign
	}
	return "▲"
}

// warning is the sign with the number that stands beside the name of a repository, "" for none.
func (a *Area) warning(p *place, repo string) string {
	n := a.overLimit(p, repo)
	if n == 0 {
		return ""
	}
	return a.styles.Render(tui.StyleWarn, a.warnSign()+" "+strconv.Itoa(n))
}

// largeSection names the largest of what is over its limits on the page of a repository. It is nil while that is not
// known, where showing it is switched off and with an older server.
func (a *Area) largeSection(p *place, repo string, width int) []cell {
	at := a.largeSpace(p)
	news, ok := a.client.Large(at, repo)
	if !ok || news.Off || !a.client.Can(proto.CapLargeFiles) {
		return nil
	}
	n := news.Files + news.Functions
	var lines []cell
	entry := func(text string) {
		a.items = append(a.items, target{repo: repo, large: true})
		lines = append(lines, a.styled(width, len(a.items)-1, text))
	}
	entries := a.client.LargeEntries(at, repo)
	for _, e := range entries[:min(len(entries), largeShownMost)] {
		name := look.BaseName(e.Path)
		if e.Function != "" {
			name = e.Function
		}
		value, limit, unit := excess(e)
		sign := a.styles.Render(tui.StyleWarn, a.warnSign()) + " "
		numbers := "  " + a.styles.Render(tui.StyleWarn, look.Grouped(value)) + " " +
			a.styles.Render(tui.StyleHint, "of "+look.Grouped(limit)+" "+unit)
		// The name is cut before the numbers are. 2 is the margin of the line.
		room := max(width-2-ansi.StringWidth(sign+numbers), largeLeastName)
		entry(sign + ansi.Truncate(tui.Escape(name), room, "…") + numbers)
	}
	button := "Show sizes"
	if n > 0 {
		button = "Show all " + strconv.Itoa(n)
	} else {
		lines = append(lines, a.line(width, tui.StyleOK, "Nothing is over its limit"))
	}
	entry(a.styles.Render(tui.StyleActive, button))
	return a.section(largeName, width, lines)
}

// excess is the first value of an entry that is over its limit.
func excess(e api.OverviewLargeEntry) (value, limit int, unit string) {
	switch {
	case e.MaxLines > 0 && e.Lines > e.MaxLines || e.MaxChars == 0 && e.MaxComplexity == 0:
		return e.Lines, e.MaxLines, "lines"
	case e.Function != "":
		return e.Complexity, e.MaxComplexity, "branches"
	}
	return e.Chars, e.MaxChars, "characters"
}
