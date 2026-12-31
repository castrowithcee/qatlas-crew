package files

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// The keys of the view of the disk usage, besides esc and those of a list.
const (
	barRefresh = "r"
	usageRow   = "du:" // names the target of a folder, followed by its index
	// The bar is at most as wide, and the size has the room of "≥ 1023.9 MB".
	usageBar, usageSize = 20, 11
)

// usage is what takes the room in a folder, in place of the list. Every other folder has a new one, so that an answer
// that comes late finds it gone.
type usage struct {
	base, dir []string // the counted folder and the shown one, below the root of the list
	client    *client.Client
	job       string // "" while none is known
	starting  bool
	reused    bool // dir is read from a count made for a folder above
	res       *api.FileUsage
	failed    string
	note      string
	cursor    int
	first     int // of the rows that show
	top, rows int // where they were drawn last
}

// openUsage counts the folder dir of the list and shows what it holds.
func (a *Area) openUsage(p *place, dir []string) {
	if !a.client.Can(proto.CapFilesUsage) {
		a.host.Outdated("Disk usage")
		return
	}
	a.countUsage(p, slices.Clone(dir))
}

// countUsage takes the place of the count before it, which it ends.
func (a *Area) countUsage(p *place, dir []string) {
	a.closeUsage(p)
	u := &usage{base: dir, dir: dir, client: a.client, starting: true}
	p.usage = u
	c := a.client
	req := api.FilesAt{Space: p.space, Root: p.root, Path: strings.Join(dir, "/")}
	direct(a, api.MethodFilesUsageStart, req, func(res api.FileUsageStarted, err error) {
		switch {
		case p.usage != u: // left meanwhile
			if err == nil {
				c.Send(api.MethodFilesUsageEnd, api.FileUsageRef{Job: res.Job})
			}
		case err != nil:
			u.starting, u.failed = false, reason(err)
		default:
			u.starting, u.job = false, res.Job
			a.readUsage(p, u)
		}
	})
}

// readUsage asks how the shown folder stands, again and again while it is counted. The server paces the answers.
func (a *Area) readUsage(p *place, u *usage) {
	req := api.FileUsageRead{FileUsageRef: api.FileUsageRef{Job: u.job}, Path: strings.Join(u.dir[len(u.base):], "/")}
	ask(a, api.MethodFilesUsageRead, req, func(res api.FileUsage, err error) {
		var e *proto.Error
		gone := errors.As(err, &e) && e.Code == api.CodeNotFound
		switch {
		case p.usage != u:
		case gone && u.reused: // another count took the place of the one before
			a.countUsage(p, u.dir)
		case gone: // not started again, views would take turns forever
			u.job, u.failed = "", "The count was stopped. Refresh counts again."
		case err != nil:
			u.failed = reason(err)
		default:
			u.res, u.reused, u.failed = &res, false, ""
			u.cursor = min(u.cursor, max(len(res.Entries)-1, 0))
			if !res.Done {
				a.readUsage(p, u)
			}
		}
	})
}

// closeUsage goes back to the list and ends the count.
func (a *Area) closeUsage(p *place) {
	if u := p.usage; u != nil && u.job != "" {
		u.client.Send(api.MethodFilesUsageEnd, api.FileUsageRef{Job: u.job})
	}
	p.usage = nil
}

// pauseUsage ends a count that goes on while the area is not on the screen.
func (a *Area) pauseUsage() {
	p := a.at
	u := p.usage
	if u == nil || u.res != nil && u.res.Done || u.failed != "" {
		return
	}
	a.closeUsage(p)
	p.usage = &usage{base: u.dir, dir: u.dir, client: u.client}
}

// resumeUsage counts again what pauseUsage ended.
func (a *Area) resumeUsage(p *place) {
	if u := p.usage; u != nil && u.job == "" && !u.starting && u.failed == "" && (u.res == nil || !u.res.Done) {
		a.countUsage(p, u.dir)
	}
}

// showUsage shows another folder, from the count at hand if that holds it.
func (a *Area) showUsage(p *place, dir []string) {
	u := p.usage
	switch {
	case u.job == "" || u.client != a.client || len(dir) < len(u.base):
		a.countUsage(p, dir)
	default:
		p.usage = &usage{base: u.base, dir: dir, client: u.client, job: u.job, reused: true}
		a.readUsage(p, p.usage)
	}
}

func (u *usage) entries() []api.FileUsageEntry {
	if u.res == nil {
		return nil
	}
	return u.res.Entries
}

// enterUsage goes into the folder of row i.
func (a *Area) enterUsage(p *place, i int) {
	u := p.usage
	all := u.entries()
	if i < 0 || i >= len(all) || !all[i].Dir {
		return
	}
	if strings.ContainsRune(all[i].Name, utf8.RuneError) {
		u.note = "This name cannot be opened."
		return
	}
	a.showUsage(p, append(slices.Clone(u.dir), all[i].Name))
}

func (u *usage) headButtons() []look.Action {
	out := []look.Action{{Key: "esc", Label: "Back"}}
	if len(u.dir) > 0 {
		out = append(out, look.Action{Key: barParent, Label: "Up"})
	}
	return append(out, look.Action{Key: barRefresh, Label: "Refresh", Desc: "Count the folder again"})
}

func (a *Area) usageKey(p *place, msg tea.KeyPressMsg) {
	u := p.usage
	move := func(to int) { u.cursor = max(min(to, len(u.entries())-1), 0) }
	switch key := msg.String(); {
	case a.keys.Is(msg, tui.ActionBack, tui.InputNavigation):
		a.closeUsage(p)
	case key == barParent && len(u.dir) > 0:
		a.showUsage(p, u.dir[:len(u.dir)-1])
	case key == barRefresh:
		a.countUsage(p, u.dir)
	case key == "enter":
		a.enterUsage(p, u.cursor)
	case key == "up":
		move(u.cursor - 1)
	case key == "down":
		move(u.cursor + 1)
	case key == "pgup":
		move(u.cursor - max(u.rows, 1))
	case key == "pgdown":
		move(u.cursor + max(u.rows, 1))
	case key == "home":
		move(0)
	case key == "end":
		move(len(u.entries()) - 1)
	}
}

// usageClick goes into the folder that was clicked.
func (a *Area) usageClick(p *place, g ui.Gesture) {
	if g.Kind != ui.Click && g.Kind != ui.DoubleClick || g.Button != ui.Left {
		return
	}
	item, ok := strings.CutPrefix(a.mouseMap().Hit(g.LX, g.LY).Item, usageRow)
	if i, err := strconv.Atoi(item); ok && err == nil {
		a.enterUsage(p, i)
	}
}

// usageState says how far the count is, and what the sizes leave open.
func (u *usage) usageState() (lines []string) {
	switch res := u.res; {
	case u.failed != "":
		return []string{u.failed}
	case res == nil:
		return []string{"Counting…"}
	case res.Failed:
		return []string{"Could not count this folder: " + res.Reason + "."}
	default:
		total := ui.SizeText(res.Used)
		if res.Partly {
			total = "at least " + total
		}
		if !res.Done {
			total = fmt.Sprintf("Counting… %d entries, %s so far", res.Counted, total)
		}
		lines = append(lines, total)
		if res.Partly {
			lines = append(lines, "Some of it cannot be read.")
		}
		if res.Sizes {
			lines = append(lines, "Sizes of files, not the room on disk.")
		}
		return lines
	}
}

func (a *Area) viewUsage(g *page, p *place) {
	u := p.usage
	a.headed(g, a.headButtons(), func(room int) (string, []tui.Target) {
		const name = "Disk usage  "
		path := strings.TrimRight(p.root, "/") + "/" + strings.Join(u.dir, "/")
		if len(u.dir) == 0 {
			path = p.root
		}
		return a.styles.Render(tui.StyleTitle, a.styles.Truncate(name, room)) + a.title(path, room-len(name)), nil
	})
	for _, line := range u.usageState() {
		g.text(a.styles, tui.StyleHint, line)
	}
	if u.note != "" {
		g.text(a.styles, tui.StyleWarn, u.note)
	}
	u.top, u.rows = len(g.lines), g.room()
	if u.res == nil || u.res.Failed || u.failed != "" {
		return
	}
	all := u.res.Entries
	if len(all) == 0 && u.res.Done {
		empty := "This folder is empty."
		if u.res.Partly {
			empty = "This folder cannot be read."
		}
		g.text(a.styles, tui.StyleHint, empty)
	}
	u.first = max(min(u.first, u.cursor, len(all)-u.rows), u.cursor-u.rows+1, 0)
	sum := int64(1)
	for _, e := range all {
		sum += e.Used
	}
	for i := u.first; i < min(u.first+u.rows, len(all)); i++ {
		if all[i].Dir {
			g.targets = append(g.targets, tui.Target{Item: usageRow + strconv.Itoa(i),
				Rect: tui.Rect{Y: len(g.lines), Width: g.width, Height: 1}})
		}
		g.lines = append(g.lines, a.usageLine(all[i], sum, g.width, i == u.cursor))
	}
}

// usageLine is the row of one entry: its name, what it takes and the bar of its share.
func (a *Area) usageLine(e api.FileUsageEntry, sum int64, width int, marked bool) string {
	styles, theme := a.iconStyles(), look.Current()
	barWidth := min(max((width-40)/3, 4), usageBar) // a narrow area needs the room for names
	nameWidth := max(width-usageSize-barWidth-2, 1)
	icon := look.FileIcon(e.Name)
	name := tui.Escape(e.Name)
	switch {
	case e.Name == "":
		name, icon = fmt.Sprintf("%d smaller entries", e.Count), look.IconFile
	case e.Dir:
		icon = look.IconFolder
	}
	mark := ""
	if e.Unreadable {
		mark = " (not readable)"
	}
	size := ui.SizeText(e.Used)
	if e.Partly || e.Unreadable {
		size = "≥ " + size
	}
	glyph := cmp.Or(styles.Icon(icon), " ")
	room := nameWidth - lipgloss.Width(glyph) - 1
	if mark != "" && lipgloss.Width(name)+len(mark) > room {
		mark = " ⚠" // the name says more than the words
	}
	left := glyph + " " + styles.Truncate(name, max(room-lipgloss.Width(mark), 1)) + mark
	left = tui.Pad(styles.Truncate(left, nameWidth), nameWidth)
	bars := int((float64(e.Used)/float64(sum))*float64(barWidth) + 0.5)
	bar := strings.Repeat("█", min(max(bars, 1), barWidth))
	right := strings.Repeat(" ", max(usageSize-lipgloss.Width(size), 0)) + size
	if marked {
		return theme.Selected.Styled(tui.Pad(left+" "+right+" "+bar, width))
	}
	return left + " " + theme.Quiet.Styled(right) + " " + theme.Accent.Styled(bar)
}
