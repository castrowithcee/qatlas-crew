package vt

import (
	"strings"
	"testing"
)

func TestErasedCellsKeepTheBackground(t *testing.T) {
	const cols, rows = 6, 4
	fill := strings.TrimSuffix(strings.Repeat("abcdef\r\n", rows), "\r\n")
	// The cells that become blank: # with the background, . without.
	tests := map[string]struct {
		seq  string
		want [rows]string
	}{
		"line to the end":     {"\x1b[2;3H\x1b[K", [rows]string{"abcdef", "ab####", "abcdef", "abcdef"}},
		"line to the start":   {"\x1b[2;3H\x1b[1K", [rows]string{"abcdef", "###def", "abcdef", "abcdef"}},
		"whole line":          {"\x1b[2;3H\x1b[2K", [rows]string{"abcdef", "######", "abcdef", "abcdef"}},
		"screen to the end":   {"\x1b[3;3H\x1b[J", [rows]string{"abcdef", "abcdef", "ab####", "######"}},
		"screen to the start": {"\x1b[2;3H\x1b[1J", [rows]string{"######", "###def", "abcdef", "abcdef"}},
		"whole screen":        {"\x1b[2J", [rows]string{"######", "######", "######", "######"}},
		"characters":          {"\x1b[2;2H\x1b[3X", [rows]string{"abcdef", "a###ef", "abcdef", "abcdef"}},
		"insert characters":   {"\x1b[2;2H\x1b[2@", [rows]string{"abcdef", "a##bcd", "abcdef", "abcdef"}},
		"delete characters":   {"\x1b[2;2H\x1b[2P", [rows]string{"abcdef", "adef##", "abcdef", "abcdef"}},
		"insert lines":        {"\x1b[2;1H\x1b[2L", [rows]string{"abcdef", "######", "######", "abcdef"}},
		"delete lines":        {"\x1b[2;1H\x1b[2M", [rows]string{"abcdef", "abcdef", "######", "######"}},
		"scroll up":           {"\x1b[S", [rows]string{"abcdef", "abcdef", "abcdef", "######"}},
		"scroll down":         {"\x1b[T", [rows]string{"######", "abcdef", "abcdef", "abcdef"}},
		"newline at the end":  {"\x1b[4;1H\n", [rows]string{"abcdef", "abcdef", "abcdef", "######"}},
		"default background":  {"\x1b[2;3H\x1b[49m\x1b[K", [rows]string{"abcdef", "ab....", "abcdef", "abcdef"}},
	}
	colors := map[string]Color{
		"\x1b[44m":            {Kind: ColorPalette, Index: 4},
		"\x1b[48;5;0m":        {Kind: ColorPalette, Index: 0},
		"\x1b[48;5;200m":      {Kind: ColorPalette, Index: 200},
		"\x1b[48;2;10;20;30m": {Kind: ColorRGB, RGB: RGB{10, 20, 30}},
		"\x1b[48;2;0;0;0m":    {Kind: ColorRGB},
	}
	for name, tt := range tests {
		for sgr, color := range colors {
			e := newEmulator(t, cols, rows)
			e.Write([]byte(fill + sgr + tt.seq))
			for y, line := range screen(t, e).Lines {
				var got strings.Builder
				for x, c := range line {
					switch {
					case c.Text != "":
						got.WriteString(c.Text)
					case c.Bg == color:
						got.WriteByte('#')
					case c.Bg == Color{}:
						got.WriteByte('.')
					default:
						t.Errorf("%s with %q: background of %d,%d = %+v", name, sgr, x, y, c.Bg)
					}
				}
				if got.String() != tt.want[y] {
					t.Errorf("%s with %q: line %d = %q, want %q", name, sgr, y, got.String(), tt.want[y])
				}
			}
		}
	}
}
