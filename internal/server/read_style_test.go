package server

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

func TestStyledTextKeepsOnlyStyles(t *testing.T) {
	in := "\x1b[31mred\x1b[0m\r\n\x1b]8;;https://example.test\x1b\\link\x1b]8;;\x07 \x1b[2J\x1b[>4;2m\x1b(Bx\x07\u009b5n\x1b[38:5:1m\n\n"
	want := "\x1b[31mred\x1b[0m\nlink x5n\x1b[38:5:1m"
	if got := styledText(in); got != want {
		t.Errorf("styledText = %q, want %q", got, want)
	}
}

func TestLastStyledText(t *testing.T) {
	s := "\x1b[1mbold\x1b[0m\x1b[32m\ngreen\nmore"
	got, cut := lastStyledText(s, 1, 1<<10)
	if want := "\x1b[32mmore\x1b[0m"; got != want || cut {
		t.Errorf("lastStyledText = %q %v, want %q", got, cut, want)
	}
	if got, _ := lastStyledText("plain", 0, 1<<10); got != "plain" {
		t.Errorf("plain text = %q", got)
	}
}

func TestColorsKeepTheColumns(t *testing.T) {
	const red, green = "\x1b[48;5;1m", "\x1b[48;5;2m"
	for name, tt := range map[string]struct{ in, plain, styled string }{
		"cursor":       {"a\x1b[10Cb|", "a          b|", "a          b|\x1b[0m"},
		"tab":          {"a\tb|", "a       b|", "a       b|\x1b[0m"},
		"start":        {"x\r\n\r\n\x1b[3Cy", "x\n\n   y", "x\n\n   y\x1b[0m"},
		"wide":         {"世\x1b[3C界", "世   界", "世   界\x1b[0m"},
		"wrapped":      {"abcdefghijklmnopqrstuv\x1b[5Cz", "abcdefghijklmnopqrst\nuv     z", "abcdefghijklmnopqrst\nuv     z\x1b[0m"},
		"end of line":  {"\x1b[41ma\x1b[K\x1b[0m\r\nb", "a\nb", "\x1b[0m" + red + "a\x1b[0m\nb\x1b[0m"},
		"erased":       {"\x1b[41ma\x1b[K\x1b[5Cb\x1b[0m", "a     b", "\x1b[0m" + red + "a     b\x1b[0m\x1b[0m"},
		"not erased":   {"\x1b[41ma\x1b[5Cb\x1b[0m", "a     b", "\x1b[0m" + red + "a\x1b[0m     " + red + "b\x1b[0m\x1b[0m"},
		"partly":       {"\x1b[41m\x1b[4X\x1b[0m\x1b[10Cz", "          z", "\x1b[0m" + red + "    \x1b[0m      " + red + "\x1b[0mz\x1b[0m"},
		"another line": {"\x1b[41m\x1b[2K\x1b[0m\r\n\x1b[42m\x1b[2K\x1b[3Cq\x1b[0m", "\n   q", "\x1b[0m" + red + "\x1b[0m\n\x1b[0m" + green + "   q\x1b[0m\x1b[0m"},
	} {
		t.Run(name, func(t *testing.T) {
			emu, err := vt.New(20, 5)
			if err != nil {
				t.Fatal(err)
			}
			defer emu.Close()
			emu.Write([]byte(tt.in))
			plain, _, err := readText(emu, api.PaneRead{})
			if err != nil {
				t.Fatal(err)
			}
			styled, _, err := readText(emu, api.PaneRead{Colors: true})
			if err != nil {
				t.Fatal(err)
			}
			if plain != tt.plain || api.StyleSequence.ReplaceAllString(styled, "") != plain {
				t.Errorf("plain %q, want %q, with colors %q", plain, tt.plain, styled)
			}
			// The last reset is that of lastStyledText.
			if want := tt.styled + styleReset; styled != want {
				t.Errorf("with colors %q, want %q", styled, want)
			}
		})
	}
}
