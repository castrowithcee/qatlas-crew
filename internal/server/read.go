package server

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

// maxReadText keeps an answer within a frame, even if JSON writes every byte
// as six.
const maxReadText = 256 << 10

func init() { methods[api.MethodPaneRead] = handle((*client).paneRead) }

func (c *client) paneRead(p api.PaneRead) (any, error) {
	if p.Source != "" && p.Source != api.SourceScreen && p.Source != api.SourceHistory {
		return nil, invalid("unknown source")
	}
	if p.Lines < 0 {
		return nil, invalid("negative number of lines")
	}
	pn, err := c.find(p.Pane)
	if err != nil {
		return nil, err
	}
	pn.mu.Lock()
	defer pn.mu.Unlock()
	res := api.PaneText{Position: pn.auto.log.end()}
	switch {
	case pn.emu != nil:
		if res.Text, res.Truncated, err = readText(pn.emu, p); err != nil {
			return nil, err
		}
	case pn.auto.gone:
		return nil, errNotRunning
	}
	return res, nil
}

func readText(emu *vt.Emulator, p api.PaneRead) (string, bool, error) {
	read, clean, cut := emu.Text, plainText, lastText
	if p.Colors {
		read, clean, cut = emu.StyledText, styledText, lastStyledText
	}
	text, err := read(p.Source == api.SourceHistory, p.Unwrap)
	if err != nil {
		return "", false, err
	}
	text, truncated := cut(clean(text), p.Lines, maxReadText)
	return text, truncated, nil
}

// plainText leaves of the control characters only line breaks and tabs, and
// drops the empty lines at the end.
func plainText(s string) string {
	return strings.TrimRight(dropControls(strings.ToValidUTF8(s, "")), "\n")
}

func dropControls(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
}

// lastText returns the last lines of s, all for 0, and at most limit bytes of
// them. truncated reports that the limit cut something.
func lastText(s string, lines, limit int) (out string, truncated bool) {
	if lines > 0 {
		at := len(s)
		for ; lines > 0 && at >= 0; lines-- {
			at = strings.LastIndexByte(s[:at], '\n')
		}
		s = s[at+1:]
	}
	if len(s) <= limit {
		return s, false
	}
	at := len(s) - limit
	for at < len(s) && !utf8.RuneStart(s[at]) {
		at++
	}
	s = s[at:]
	if i := strings.IndexByte(s, '\n'); i >= 0 && i+1 < len(s) {
		s = s[i+1:]
	}
	return s, true
}
