package vt

import "go.mitchellh.com/libghostty"

// kittyPlaceholder marks cells that stand for an image.
const kittyPlaceholder = 0x10EEEE

// glyph is one character of a row with the cells it covers.
type glyph struct {
	text       string
	col, width int
	// spacer is the padding left where a wide character did not fit.
	spacer bool
}

type textRow struct {
	glyphs []glyph
	// wrapped means the line continues in the next row.
	wrapped bool
}

// row reads one row of the screen.
func (e *Emulator) row(y int) (textRow, error) {
	cols, _ := e.gridSize()
	var out textRow
	for x := 0; x < cols; x++ {
		ref, err := e.term.GridRef(screenPoint(Pos{Row: y, Col: x}))
		if err != nil {
			return out, err
		}
		if x == 0 {
			r, err := ref.Row()
			if err != nil {
				return out, err
			}
			if out.wrapped, err = r.Wrap(); err != nil {
				return out, err
			}
		}
		g, ok, err := readGlyph(ref, x)
		if err != nil {
			return out, err
		}
		if ok {
			out.glyphs = append(out.glyphs, g)
		}
	}
	return out, nil
}

// readGlyph reports false for the second cell of a wide character.
func readGlyph(ref *libghostty.GridRef, x int) (glyph, bool, error) {
	g := glyph{text: " ", col: x, width: 1}
	cell, err := ref.Cell()
	if err != nil {
		return g, false, err
	}
	switch wide, err := cell.Wide(); {
	case err != nil:
		return g, false, err
	case wide == libghostty.CellWideSpacerTail:
		return g, false, nil
	case wide == libghostty.CellWideSpacerHead:
		g.spacer = true
		return g, true, nil
	case wide == libghostty.CellWideWide:
		g.width = 2
	}
	if has, err := cell.HasText(); err != nil || !has {
		return g, true, err
	}
	points, err := ref.Graphemes()
	if err != nil {
		return g, false, err
	}
	if len(points) > 0 && points[0] != kittyPlaceholder {
		runes := make([]rune, len(points))
		for i, p := range points {
			runes[i] = rune(p)
		}
		g.text = string(runes)
	}
	return g, true, nil
}

// lineStart returns the first row of the line that row y belongs to.
func (e *Emulator) lineStart(y int) int {
	for y > 0 && e.wraps(y-1) {
		y--
	}
	return y
}

func (e *Emulator) wraps(y int) bool {
	ref, err := e.term.GridRef(screenPoint(Pos{Row: y}))
	if err != nil {
		return false
	}
	r, err := ref.Row()
	if err != nil {
		return false
	}
	wrapped, err := r.Wrap()
	return err == nil && wrapped
}
