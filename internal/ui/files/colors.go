package files

import (
	"context"
	"errors"
	"fmt"

	"github.com/castrowithcee/qatlas-kit/highlight"
	"github.com/castrowithcee/qatlas-kit/highlight/code"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// colorParts finds the sections of text in the language of the file name, part by part.
type colorParts func(ctx context.Context, name, text string, part func([][]tui.TextSpan)) error

// colorer colors texts of the file outside of the event loop, until life ends.
func (f *File) colorer(life context.Context) tui.HighlightParts {
	name, parts := f.path, f.parts
	return func(ctx context.Context, text string, part func([][]tui.TextSpan)) error {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		defer context.AfterFunc(life, cancel)()
		return parts(ctx, name, text, part)
	}
}

// docs are all documents that may have a coloring under way.
func (f *File) docs() []*document {
	out := []*document{f.doc}
	if f.blame != nil {
		for _, v := range f.blame.versions {
			if v.doc != nil {
				out = append(out, v.doc)
			}
		}
	}
	return out
}

// recolor goes on with the colors of what may show.
func (f *File) recolor() {
	if f.Editing() {
		if cmd := f.buf.editor.Recolor(); cmd != nil {
			f.cmds = append(f.cmds, cmd)
		}
		return
	}
	for _, d := range f.docs() {
		if d.view == nil {
			continue
		}
		if cmd := d.view.Recolor(); cmd != nil {
			f.cmds = append(f.cmds, cmd)
		}
	}
}

// colorNote says why a text of a known language has no colors, or not all of them.
func (f *File) colorNote(g *page, err error) {
	if err == nil || errors.Is(err, context.Canceled) {
		return
	}
	why := "Colors are missing: coloring failed."
	switch {
	case errors.Is(err, highlight.ErrTooLarge):
		why = "Colors are missing: the text is too large."
	case errors.Is(err, highlight.ErrLongLine):
		why = fmt.Sprintf("Colors are missing on lines longer than %d KiB.", highlight.MaxLineBytes>>10)
	case errors.Is(err, highlight.ErrBinary):
		why = "Colors are missing: the text looks like binary data."
	case errors.Is(err, code.ErrStalled):
		why = "Colors are missing: coloring took too long."
	case errors.Is(err, code.ErrBusy):
		why = "Colors are missing: an earlier coloring is still running."
	}
	for _, row := range look.LevelHint.Lines(f.iconStyles(), why, g.width) {
		g.body(row, nil)
	}
}
