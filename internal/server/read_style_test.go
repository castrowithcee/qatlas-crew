package server

import "testing"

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
