package files

import (
	"path"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// largeAt names the folder whose large files show in the list: that of the tab, or in the Files window, which is of no
// space, that of the active tab.
func (a *Area) largeAt() state.ID {
	if p := a.at; !p.roams && p.space != "" {
		return a.client.FolderKeyOf(p.tab, p.space)
	}
	return a.client.FolderKey()
}

// askLarge keeps what is over its limits current for the list on the screen.
func (a *Area) askLarge() {
	if !a.shown {
		return
	}
	at := a.largeAt()
	a.client.AskFolderRepo(at, nil)
	if repo, ok := a.client.FolderRepo(at); ok {
		a.client.WantLarge(at, repo.Repo, true, nil)
	}
}

// largeRow is a listed file that is over a limit, with what its sign says.
type largeRow struct{ name, tip string }

// largeRows are the rows of the files over a limit, by their items.
func (a *Area) largeRows(p *place) map[string]largeRow {
	at := a.largeAt()
	repo, ok := a.client.FolderRepo(at)
	if !ok {
		return nil
	}
	if news, known := a.client.Large(at, repo.Repo); !known || news.Off {
		return nil
	}
	tips := largeTips(a.client, at, repo)
	out := map[string]largeRow{}
	for _, l := range p.shows() {
		for _, e := range l.entries {
			full := path.Join(strings.ReplaceAll(p.root, `\`, "/"), keyOf(l.dir), e.Name)
			if tip, over := tips[full]; over && l.has(e.Name) {
				out[p.rowOf(entryPath(l.dir, e.Name))] = largeRow{e.Name, tip}
			}
		}
	}
	return out
}

// largeTips are what to say about each file over a limit, by its full path.
func largeTips(c *client.Client, at state.ID, repo client.FolderRepo) map[string]string {
	root := strings.ReplaceAll(repo.Root, `\`, "/")
	out := map[string]string{}
	for _, e := range c.LargeEntries(at, repo.Repo) {
		if e.Function == "" && len(e.Over) > 0 {
			out[path.Join(root, e.Path)] = largeTip(e)
		}
	}
	return out
}

func largeTip(e api.OverviewLargeEntry) string {
	value, limit, unit := e.Lines, e.MaxLines, "lines"
	if !(e.MaxLines > 0 && e.Lines > e.MaxLines) && e.MaxChars > 0 {
		value, limit, unit = e.Chars, e.MaxChars, "characters"
	}
	return grouped(value) + " " + unit + ", limit " + grouped(limit)
}

// grouped is n with its thousands apart.
func grouped(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// dressLarge puts the sign of a warning behind the names of the files over a limit, and returns a target for each
// that explains it. A click on it does what one on its row does.
func (a *Area) dressLarge(p *place, lines []string, targets []tui.Target) (signs []tui.Target) {
	rows := a.largeRows(p)
	if len(rows) == 0 {
		return nil
	}
	styles := a.host.WithIcons(a.styles)
	sign := styles.Icon(icons.Warning)
	if sign == "" {
		sign = "▲"
	}
	for _, t := range targets {
		row, ok := rows[t.Item]
		if !ok || t.Rect.Y < 0 || t.Rect.Y >= len(lines) {
			continue
		}
		delete(rows, t.Item) // a row has more than one target
		line, x, ok := dressWarn(lines[t.Rect.Y], tui.Escape(row.name), styles.Render(tui.StyleWarn, sign))
		if !ok {
			continue
		}
		lines[t.Rect.Y] = line
		t.Rect.X, t.Rect.Width, t.Tip, t.TipKey = x, 1, row.tip, ""
		signs = append(signs, t)
	}
	return signs
}

// dressWarn puts the drawn sign one cell behind name, in place of its end where there is no room. It keeps the fill of
// the row and reports the cell.
func dressWarn(line, name, sign string) (out string, x int, ok bool) {
	plain := ansi.Strip(line)
	width := lipgloss.Width(line)
	before, _, found := strings.Cut(plain, name)
	x = lipgloss.Width(before) + lipgloss.Width(name) + 1
	cut := false
	if !found {
		if before, _, found = strings.Cut(plain, "…"); !found {
			return line, 0, false
		}
		x, cut = lipgloss.Width(before), true
	}
	screen := uv.NewScreenBuffer(width, 1)
	uv.NewStyledString(line).Draw(screen, screen.Bounds())
	blank := func(i int) bool { return i >= 0 && i < width && screen.CellAt(i, 0).Content == " " }
	put := func(i int, cell uv.Cell) {
		old := screen.CellAt(i, 0)
		cell.Style.Bg = old.Style.Bg
		screen.SetCell(i, 0, &cell)
	}
	if cut || !blank(x-1) || !blank(x) {
		if !cut {
			x = lipgloss.Width(before) + lipgloss.Width(name) - 1
		}
		if x < 2 || x >= width {
			return line, 0, false
		}
		dots := *screen.CellAt(x-2, 0)
		dots.Content, dots.Width = "…", 1
		put(x-2, dots)
		gap := dots
		gap.Content = " "
		put(x-1, gap)
	}
	mark := uv.NewScreenBuffer(1, 1)
	uv.NewStyledString(sign).Draw(mark, mark.Bounds())
	put(x, *mark.CellAt(0, 0))
	return screen.Render(), x, true
}
