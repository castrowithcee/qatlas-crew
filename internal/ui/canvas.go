package ui

import (
	"hash/fnv"
	"image/color"
	"strconv"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// canvas is one frame. width measures text as the renderer of the terminal
// does.
type canvas struct {
	*uv.Buffer
	width ansi.Method
	fg    paint
	bg    paint
	// ground colors the cells of qcrew that name no color of their own.
	ground uv.Style
	// profile is what the cells of qcrew are reduced to.
	profile tui.ColorProfile
	// link is the last hyperlink drawn, since neighbors mostly share theirs.
	link uv.Link
	// ownFiles says that qcrew opens what is drawn as a link to a file, so that the terminal gets none.
	ownFiles bool
	// images are the pictures of the panes. covered holds the layer in which
	// qcrew drew each cell last, nil without pictures.
	images  []drawnImage
	covered []uint16
	layer   uint16
	// icons are the cells of the icons of qcrew.
	icons []iconCell
}

// hyperlink is the link of a cell for the terminal, none for an address that
// may not go there. The id keeps the cells of an address one link, also over
// the rows of a pane, which a frame separates on the screen.
func (c *canvas) hyperlink(url string) uv.Link {
	if url == "" || c.ownFiles && isFileLink(url) {
		return uv.Link{}
	}
	if url != c.link.URL {
		if !proto.SafeLink(url) {
			return uv.Link{}
		}
		h := fnv.New64a()
		_, _ = h.Write([]byte(url))
		c.link = uv.Link{URL: url, Params: "id=" + strconv.FormatUint(h.Sum64(), 36)}
	}
	return c.link
}

func isFileLink(url string) bool { return len(url) >= 7 && strings.EqualFold(url[:7], "file://") }

// paint covers the canvas with ground.
func (c *canvas) paint(ground uv.Style) {
	c.ground = ground
	if ground.IsZero() {
		return
	}
	for y := range c.Height() {
		for x := range c.Width() {
			c.SetCell(x, y, &uv.EmptyCell)
		}
	}
}

// SetCell sets a cell of qcrew itself. Cells of programs go to the buffer as
// they are.
func (c *canvas) SetCell(x, y int, cell *uv.Cell) {
	if cell == nil {
		c.cover(x, y, 1)
		c.Buffer.SetCell(x, y, nil)
		return
	}
	painted := *cell
	s := &painted.Style
	if !c.ground.IsZero() {
		if s.Fg == nil {
			s.Fg = c.ground.Fg
		}
		if s.Bg == nil {
			s.Bg = c.ground.Bg
		}
	}
	s.Fg, s.Bg, s.UnderlineColor = c.reduce(s.Fg), c.reduce(s.Bg), c.reduce(s.UnderlineColor)
	c.cover(x, y, cell.Width)
	c.Buffer.SetCell(x, y, &painted)
}

// reduce returns the color for a terminal of the profile of the canvas.
func (c *canvas) reduce(from color.Color) color.Color { return reduce(c.profile, from) }

func reduce(profile tui.ColorProfile, from color.Color) color.Color {
	if from == nil {
		return nil
	}
	switch profile {
	case tui.ProfileMono:
		return nil
	case tui.ProfileANSI16:
		return colorprofile.ANSI.Convert(from)
	case tui.ProfileANSI256:
		return colorprofile.ANSI256.Convert(from)
	}
	return from
}

// ClearArea empties cells for something of qcrew on top. That of the buffer
// would not paint them.
func (c *canvas) ClearArea(area uv.Rectangle) {
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			c.SetCell(x, y, &uv.EmptyCell)
		}
	}
}

// paint remembers the last color, since neighbors mostly share theirs.
type paint struct {
	from proto.Color
	to   color.Color
	// unset is what a cell without a color gets and ansi replaces the first
	// sixteen, both nil for the colors of the terminal.
	unset color.Color
	ansi  *[16]color.Color
}

func newCanvas(w, h int, width ansi.Method) *canvas {
	return &canvas{Buffer: uv.NewBuffer(w, h), width: width}
}

func (p *paint) color(c proto.Color) color.Color {
	if c != p.from {
		p.from, p.to = c, p.translate(c)
	}
	return p.to
}

func (p *paint) translate(c proto.Color) color.Color {
	switch {
	case c.Kind == proto.ColorDefault:
		return p.unset
	case p.ansi != nil && c.Kind == proto.ColorIndexed && c.A < 16:
		return p.ansi[c.A]
	}
	return wireColor(c)
}

func wireColor(c proto.Color) color.Color {
	switch {
	case c.Kind == proto.ColorRGB:
		return color.RGBA{c.A, c.B, c.C, 0xff}
	case c.Kind == proto.ColorIndexed && c.A < 16:
		return ansi.BasicColor(c.A)
	case c.Kind == proto.ColorIndexed:
		return ansi.IndexedColor(c.A)
	}
	return nil
}

var attrs = []struct {
	from uint16
	to   uint8
}{
	{proto.AttrBold, uv.AttrBold}, {proto.AttrFaint, uv.AttrFaint}, {proto.AttrItalic, uv.AttrItalic},
	{proto.AttrBlink, uv.AttrBlink}, {proto.AttrInverse, uv.AttrReverse},
	{proto.AttrInvisible, uv.AttrConceal}, {proto.AttrStrike, uv.AttrStrikethrough},
}

var underlines = [...]uv.Underline{
	0:                     uv.UnderlineNone,
	proto.UnderlineSingle: uv.UnderlineSingle, proto.UnderlineDouble: uv.UnderlineDouble,
	proto.UnderlineCurly: uv.UnderlineCurly, proto.UnderlineDotted: uv.UnderlineDotted,
	proto.UnderlineDashed: uv.UnderlineDashed,
}

func (c *canvas) style(p *proto.Cell) uv.Style {
	s := uv.Style{Fg: c.fg.color(p.Fg), Bg: c.bg.color(p.Bg)}
	if p.Attrs&^proto.AttrWide == 0 {
		return s
	}
	for _, a := range attrs {
		if p.Attrs&a.from != 0 {
			s.Attrs |= a.to
		}
	}
	s.Underline = underlines[p.Underline]
	underline := paint{ansi: c.fg.ansi}
	s.UnderlineColor = underline.translate(p.UnderlineColor)
	return s
}

// row draws the cells of a pane from x on, w columns at most. Those selected
// reports are marked.
func (c *canvas) row(x, y, w int, cells []proto.Cell, selected func(col int) bool) {
	for col := 0; col < len(cells) && col < w; col++ {
		p := &cells[col]
		style, link := c.style(p), c.hyperlink(p.Link)
		switch t := look.Current(); {
		case p.Attrs&proto.AttrCurrentMatch != 0:
			style = t.CurrentMatch
		case selected(col):
			style.Attrs ^= uv.AttrReverse
		case p.Attrs&proto.AttrMatch != 0:
			style = t.Match
		}
		set := func(at int, content string, width int) {
			c.Buffer.SetCell(x+at, y, &uv.Cell{Content: content, Width: width, Style: style, Link: link})
		}
		if p.Attrs&proto.AttrWide == 0 {
			set(col, c.fit(p.Text, 1), 1)
			continue
		}
		if col+1 >= w || col+1 >= len(cells) { // half of it is cut off
			set(col, " ", 1)
			continue
		}
		if text := c.fit(p.Text, 2); text != "" {
			set(col, text, 2)
		} else {
			// The terminal draws it narrow or not at all.
			set(col, c.fit(p.Text, 1), 1)
			set(col+1, " ", 1)
		}
		col++
	}
}

// fit returns text if the renderer gives it exactly the given columns, else its
// first character if that does. Otherwise it returns a blank for one column
// and nothing for two: a cell of another width would move the rest of the row.
func (c *canvas) fit(text string, columns int) string {
	if columns == 1 && len(text) == 1 && text[0] >= ' ' && text[0] < 0x7f {
		return text
	}
	text = strings.ToValidUTF8(text, string(unicode.ReplacementChar))
	if text != "" && !strings.ContainsFunc(text, harmful) {
		if c.width.StringWidth(text) == columns {
			return text
		}
		for _, r := range text {
			if first := string(r); c.width.StringWidth(first) == columns {
				return first
			}
			break
		}
	}
	if columns == 1 {
		return " "
	}
	return ""
}

// harmful reports characters that would act on the terminal or reorder text
// around them.
func harmful(r rune) bool {
	return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control, unicode.Zl, unicode.Zp)
}

// clean makes text from a program safe to print. Line breaks stay if asked.
func clean(s string, lines bool) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' && lines:
			return r
		case r == '\n' || r == '\t':
			return ' '
		case harmful(r):
			return -1
		}
		return r
	}, s)
}

// text writes clean text in at most w columns and returns how many it took.
func (c *canvas) text(x, y, w int, s string, style uv.Style) int {
	used := 0
	for s = c.width.Truncate(s, w, "…"); s != ""; {
		cluster, width := ansi.FirstGraphemeCluster(s, c.width)
		if cluster == "" {
			break
		}
		if width > 0 {
			c.SetCell(x+used, y, &uv.Cell{Content: cluster, Width: width, Style: style})
			used += width
		}
		s = s[len(cluster):]
	}
	return used
}

// render returns the frame as styled text.
func (c *canvas) render() string {
	var b strings.Builder
	for y, line := range c.Lines {
		if y > 0 {
			b.WriteByte('\n')
		}
		c.renderLine(&b, line)
	}
	return b.String()
}

// renderLine leaves out blanks at the end.
func (c *canvas) renderLine(b *strings.Builder, line uv.Line) {
	end := len(line)
	for end > 0 && line[end-1] == uv.EmptyCell {
		end--
	}
	var pen uv.Style
	var link uv.Link
	before := ""
	for i := range line[:end] {
		cell := &line[i]
		if cell.Width == 0 {
			continue // the second half of a wide character
		}
		switch {
		case c.joins(before, cell.Content):
			b.WriteString(ansi.ResetStyle)
			b.WriteString(cell.Style.String())
		case pen != cell.Style:
			b.WriteString(cell.Style.Diff(&pen))
		}
		pen = cell.Style
		if link != cell.Link {
			link = cell.Link
			b.WriteString(ansi.SetHyperlink(link.URL, link.Params))
		}
		b.WriteString(cell.Content)
		before = cell.Content
	}
	if !link.IsZero() {
		b.WriteString(ansi.ResetHyperlink())
	}
	if !pen.IsZero() {
		b.WriteString(ansi.ResetStyle)
	}
}

// joins reports whether two neighbors would be read as one character, such as
// the halves of a flag. A sequence between them keeps them apart.
func (c *canvas) joins(a, b string) bool {
	if plain(a) || plain(b) {
		return false
	}
	return c.width.StringWidth(a+b) != c.width.StringWidth(a)+c.width.StringWidth(b)
}

// plain reports text that never joins: ASCII, box drawing and blocks.
func plain(s string) bool {
	return len(s) <= 1 || len(s) == 3 && s >= "\u2500" && s < "\u25a0"
}
