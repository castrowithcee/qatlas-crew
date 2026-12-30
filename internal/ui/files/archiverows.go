package files

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

// The browser knows only folders that open. The rows of archives are drawn as those of the files they are: without
// the "/" of a folder, with their size, and saying that an open one can only be read.

const readOnlyHint = "  read only"

type archiveRow struct {
	name string
	size int64
}

// archiveRows are the archives that show, by the items of their rows.
func (p *place) archiveRows() map[string]archiveRow {
	out := map[string]archiveRow{}
	for _, l := range p.shows() {
		for _, e := range l.entries {
			if !expandable(e) || !l.has(e.Name) {
				continue
			}
			row := archiveRow{e.Name, e.Size}
			if e.Kind == api.FileKindLink {
				row.size = archiveSize // a link shows none
			}
			out[p.rowOf(entryPath(l.dir, e.Name))] = row
		}
	}
	return out
}

// dressArchives changes the rows of lines. expanded is the sign before an open folder, which alone knows at once
// that one was closed.
func dressArchives(p *place, lines []string, targets []tui.Target, expanded string) {
	rows := p.archiveRows()
	if len(rows) == 0 {
		return
	}
	sizeEnd := -1
	for _, line := range lines {
		if before, _, ok := strings.Cut(ansi.Strip(line), "SIZE"); ok {
			sizeEnd = lipgloss.Width(before) + len("SIZE")
			break
		}
	}
	for _, t := range targets {
		row, ok := rows[t.Item]
		if ok && t.Rect.Y >= 0 && t.Rect.Y < len(lines) {
			lines[t.Rect.Y] = dressArchive(lines[t.Rect.Y], row, sizeEnd, expanded)
		}
	}
}

// dressArchive changes the cells of a row and keeps their styles.
func dressArchive(line string, row archiveRow, sizeEnd int, expanded string) string {
	plain := ansi.Strip(line)
	name := tui.Escape(row.name)
	before, after, ok := strings.Cut(plain, name)
	if !ok {
		return line // cut short, there is no room for more anyway
	}
	width := lipgloss.Width(line)
	screen := uv.NewScreenBuffer(width, 1)
	uv.NewStyledString(line).Draw(screen, screen.Bounds())
	x := lipgloss.Width(before) + lipgloss.Width(name)
	blank := func(i int) bool { return i >= 0 && i < width && screen.CellAt(i, 0).Content == " " }
	put := func(at int, text string, faint bool) {
		for i, r := range []rune(text) {
			cell := *screen.CellAt(at+i, 0)
			cell.Content = string(r)
			if faint {
				cell.Style.Attrs |= uv.AttrFaint
			}
			screen.SetCell(at+i, 0, &cell)
		}
	}
	if strings.HasPrefix(after, "/") {
		put(x, " ", false)
	}
	if strings.Contains(before, expanded) {
		room := 0
		for blank(x + room) {
			room++
		}
		if room > len(readOnlyHint) {
			put(x, readOnlyHint, true)
		}
	}
	if size := archiveBytes(row.size); size != "" && sizeEnd >= 0 {
		at := sizeEnd - len(size)
		free := at > x
		for i := range len(size) {
			free = free && blank(at+i)
		}
		if free {
			put(at, size, false)
		}
	}
	return screen.Render()
}

// archiveBytes writes a size as the browser does, "" for none.
func archiveBytes(n int64) string {
	if n < 0 {
		return ""
	}
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	size, units := float64(n)/1024, []string{"KiB", "MiB", "GiB", "TiB", "PiB"}
	i := 0
	for ; size >= 1024 && i < len(units)-1; i++ {
		size /= 1024
	}
	return fmt.Sprintf("%.1f %s", size, units[i])
}
