package files

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/castrowithcee/qatlas-kit/picture"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

const barCells = 25

// showsMedia reports that the file is known to be a picture, so that it shows as one.
func (f *File) showsMedia() bool {
	m := f.media
	if m == nil || m.none || f.Editing() || !f.mayBeMedia(f.shownDoc()) {
		return false
	}
	return m.looked || m.img != nil || m.stopped || m.problem != noProblem || m.fetch != nil && m.fetch.known.Load()
}

// mediaActions are the buttons in the middle of the area.
func (f *File) mediaActions() []look.Action {
	m := f.media
	if !f.showsMedia() {
		return nil
	}
	again := look.Action{ID: doLoadPicture, Label: "Load again", Desc: "Load the file", Active: true}
	switch {
	case m.stopped || m.problem == unreadPicture:
		return []look.Action{again}
	case m.fetch != nil && m.img == nil && m.problem == noProblem:
		return []look.Action{{ID: doStopPicture, Label: "Cancel", Desc: "End loading the picture"}}
	}
	return nil
}

// middle is what stands in place of the picture: lines of text, then buttons.
type middle struct {
	lines   []string
	buttons []look.Action
}

// viewMedia draws the picture or why there is none, and what it is below.
func (f *File) viewMedia(g *page, m *media) {
	styles := f.iconStyles()
	info := f.mediaInfo(m)
	height := g.room()
	if height > 3 {
		height -= 2
	}
	top := len(g.lines)
	drawn := m.img != nil && f.drawsPictures() && m.problem == noProblem && !m.stopped
	if drawn {
		f.pic.Set(m.img)
		for _, line := range strings.Split(f.pic.View(max(g.width-2, 0), height), "\n") {
			g.body(" "+line, nil)
		}
	} else {
		f.viewMiddle(g, styles, f.mediaMiddle(styles, m, info, g.width), height)
	}
	for len(g.lines)-top < height {
		g.body("", nil)
	}
	if g.room() >= 2 {
		g.body(styles.Render(tui.StyleBorder, strings.Repeat("─", max(g.width, 0))), nil)
		g.body(" "+styles.Render(tui.StyleHint, styles.Truncate(info, max(g.width-1, 0))), nil)
	}
}

// mediaInfo is format, size in pixels and in bytes, as far as they are known.
func (f *File) mediaInfo(m *media) string {
	size := archiveBytes(m.size)
	if m.problem == damagedPicture || m.info.Format == "" || m.fetch != nil && m.img == nil {
		return size
	}
	return pictureInfo(m.info, size)
}

func pictureInfo(info picture.Info, size string) string {
	out := string(info.Format)
	if info.Width > 0 && info.Height > 0 {
		out += "  " + grouped(info.Width) + " × " + grouped(info.Height)
	}
	return out + "  " + size
}

func (f *File) mediaMiddle(styles tui.Styles, m *media, info string, width int) (out middle) {
	say := func(level look.Level, title, detail string) {
		out.lines = level.Lines(styles, title, width)
		out.lines = append(out.lines, styles.Render(tui.StyleHint, styles.Truncate(detail, width)))
		out.buttons = []look.Action{{ID: doPreview, Label: previewLabels[doPreview], Active: true}}
	}
	switch {
	case m.problem == damagedPicture:
		say(look.LevelCritical, "This picture is damaged", "It cannot be drawn. The browser may still show a part of it.")
	case m.problem == hugePicture:
		say(look.LevelWarning, "Too large to show: "+archiveBytes(m.size)+".", "A picture opens up to "+
			archiveBytes(picture.DefaultMaxBytes)+" and "+grouped(picture.DefaultMaxPixels/1_000_000)+" million pixels.")
	case m.problem == unreadPicture:
		out.lines = look.LevelWarning.Lines(styles, m.why, width)
		out.buttons = f.mediaActions()
	case m.stopped:
		out.lines = []string{styles.Render(tui.StyleHint, "Stopped loading.")}
		out.buttons = f.mediaActions()
	case m.fetch != nil && f.pic != nil && f.pic.Available():
		out.lines = []string{"Loading " + archiveBytes(m.size), progressLine(styles, m.fetch.percent(), width)}
		out.buttons = f.mediaActions()
	case m.fetch == nil:
		say(look.LevelHint, "This terminal shows no pictures", info)
	}
	return out
}

func progressLine(styles tui.Styles, percent, width int) string {
	cells := max(min(barCells, width-8), 0)
	full := percent * cells / 100
	accent := look.Current().Accent
	return accent.Styled(strings.Repeat("█", full)) +
		styles.Render(tui.StyleHint, strings.Repeat("░", cells-full)) + " " + strconv.Itoa(percent) + " %"
}

// viewMiddle centers text and buttons in height lines.
func (f *File) viewMiddle(g *page, styles tui.Styles, m middle, height int) {
	rows := len(m.lines) + len(m.buttons)
	for range max((height-rows)/2, 0) {
		g.body("", nil)
	}
	center := func(w int) int { return max((g.width-w)/2, 0) }
	for _, line := range m.lines {
		g.body(strings.Repeat(" ", center(lipgloss.Width(line)))+line, nil)
	}
	theme := look.Current()
	for _, b := range look.Iconed(styles, m.buttons) {
		style := theme.Button
		if b.Active {
			style = theme.ButtonAccent
		}
		text := styles.Truncate(" "+strings.TrimSpace(b.Icon+" "+b.Label)+" ", g.width)
		x, w := center(lipgloss.Width(text)), lipgloss.Width(text)
		g.body(strings.Repeat(" ", x)+style.Styled(text),
			[]tui.Target{look.TitleTarget(b.ID, tui.Rect{X: x, Width: w, Height: 1})})
	}
}
