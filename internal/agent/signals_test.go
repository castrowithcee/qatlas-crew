package agent

import (
	"strings"
	"testing"
)

func TestSignals(t *testing.T) {
	long := strings.Repeat("a", maxSequence+10)
	for name, tt := range map[string]struct{ in, title, progress string }{
		"title":              {in: "x\x1b]2;one\x07y", title: "one"},
		"title and icon":     {in: "\x1b]0;one\x1b\\", title: "one"},
		"icon only":          {in: "\x1b]1;one\x07"},
		"last one wins":      {in: "\x1b]0;one\x07\x1b]2;⠋ two; three\x07", title: "⠋ two; three"},
		"empty":              {in: "\x1b]0;one\x07\x1b]0;\x07"},
		"no text":            {in: "\x1b]0;one\x07\x1b]0\x07", title: "one"},
		"progress":           {in: "\x1b]9;4;1;-1\x07", progress: "4;1;-1"},
		"other commands":     {in: "\x1b]8;;https://example.com\x07\x1b]52;c;eA==\x07"},
		"unfinished":         {in: "\x1b]0;one"},
		"cancelled":          {in: "\x1b]0;one\x18\x07\x1b]0;two\x1a\x07"},
		"replaced":           {in: "\x1b]0;one\x1b]0;two\x07", title: "two"},
		"broken by a CSI":    {in: "\x1b]0;one\x1b[31mtwo\x07"},
		"inside a DCS":       {in: "\x1bPq\x1b\\\x1b]0;one\x07", title: "one"},
		"too long":           {in: "\x1b]0;" + long + "\x07\x1b]2;one\x07", title: "one"},
		"too long, ST":       {in: "\x1b]0;" + long + "\x1b\\\x1b]2;one\x07", title: "one"},
		"long text":          {in: "\x1b]0;" + strings.Repeat("ä", 300) + "\x07", title: strings.Repeat("ä", maxSignalText)},
		"control characters": {in: "\x1b]0;a\x01\tb\u0085c\x07", title: "abc"},
		"not UTF-8":          {in: "\x1b]0;a\xffb\x07", title: "a\uFFFDb"},
	} {
		t.Run(name, func(t *testing.T) {
			var whole, bytewise Signals
			whole.Write([]byte(tt.in))
			for i := range len(tt.in) {
				bytewise.Write([]byte(tt.in[i : i+1]))
			}
			for how, s := range map[string]*Signals{"whole": &whole, "byte by byte": &bytewise} {
				if s.Title != tt.title || s.Progress != tt.progress {
					t.Errorf("%s: title %q, progress %q", how, s.Title, s.Progress)
				}
				if cap(s.body) > 2*maxSequence {
					t.Errorf("%s: keeps %d bytes", how, cap(s.body))
				}
			}
		})
	}
}

func TestSignalsForget(t *testing.T) {
	var s Signals
	s.Write([]byte("\x1b]0;one\x07\x1b]9;4;3;\x07\x1b]0;tw"))
	s.Forget()
	if s.Title != "" || s.Progress != "" {
		t.Errorf("still knows %q, %q", s.Title, s.Progress)
	}
	if s.Write([]byte("o\x07")); s.Title != "two" {
		t.Errorf("a sequence that had begun is lost: %q", s.Title)
	}
}
