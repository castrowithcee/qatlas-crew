package server

import (
	"strings"
	"testing"
)

func TestTextLog(t *testing.T) {
	for name, tc := range map[string]struct{ in, want string }{
		"styles":         {"\x1b[1;31mred\x1b[0m text", "red text"},
		"crlf":           {"a\r\nb\n", "a\nb\n"},
		"overwrite":      {"10%\r20%\r\n", "10%\n20%\n"},
		"titles":         {"\x1b]0;title\x07a\x1b]8;;u\x1b\\b\x1bPq\x1b\\c", "abc"},
		"charset":        {"\x1b(Bx\x1b=y", "xy"},
		"controls":       {"a\x00\x01\x7f\u0085b\xff\xc3(", "ab("},
		"forward":        {"a\x1b[3Cb\x1b[8Gc", "a   b  c"},
		"back":           {"abc\x1b[1Gx", "abc\nx"},
		"other line":     {"\x1b[2;1Hone\x1b[3;3Htwo\x1b[3;8Hend", "one\n  two  end"},
		"cursor parking": {"a\x1b[5;5H\x1b[?25l\x1b[9;1H", "a"},
		"repeat":         {"-\x1b[3b", "----"},
		"other screen":   {"a\x1b[?1049hb", "a\nb"},
		"wide and tab":   {"ü€\t界", "ü€\t界"},
	} {
		// Every split of the input must give the same text.
		for cut := range len(tc.in) + 1 {
			var l textLog
			l.write([]byte(tc.in[:cut]))
			l.write([]byte(tc.in[cut:]))
			if got := l.since(0); got != tc.want {
				t.Errorf("%s, cut at %d: %q, want %q", name, cut, got, tc.want)
				break
			}
		}
	}
}

func TestTextLogKeepsTheEnd(t *testing.T) {
	var l textLog
	line := strings.Repeat("ä", 500) + "\n"
	total := 0
	for range 2000 {
		l.write([]byte(line))
		total += len(line)
	}
	if l.end() != uint64(total) || l.start == 0 || len(l.buf) > maxTextLog*5/4 {
		t.Fatalf("end %d of %d, start %d, kept %d", l.end(), total, l.start, len(l.buf))
	}
	if got := l.since(l.start); !strings.HasPrefix(got, "ä") {
		t.Errorf("the kept text starts with %q", got[:4])
	}
}

func TestLastText(t *testing.T) {
	for _, tc := range []struct {
		lines, limit int
		want         string
		truncated    bool
	}{
		{0, 100, "one\ntwo\nthree", false},
		{1, 100, "three", false},
		{2, 100, "two\nthree", false},
		{9, 100, "one\ntwo\nthree", false},
		{0, 8, "three", true},
	} {
		got, cut := lastText("one\ntwo\nthree", tc.lines, tc.limit)
		if got != tc.want || cut != tc.truncated {
			t.Errorf("lastText(%d, %d) = %q, %v", tc.lines, tc.limit, got, cut)
		}
	}
}

func TestTextLogWipe(t *testing.T) {
	var l textLog
	l.write([]byte("old line\r\nmore\x1b["))
	end := l.end()
	l.wipe()
	if l.end() != end || l.since(end) != "" {
		t.Fatalf("end %d, want %d, text %q", l.end(), end, l.since(end))
	}
	l.write([]byte("31mnew")) // the rest of the sequence
	if got := l.since(end); got != "new" {
		t.Errorf("%q", got)
	}
}
