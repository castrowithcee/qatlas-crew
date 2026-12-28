package server

import (
	"slices"
	"strings"
	"testing"
)

func TestPastesAreNoted(t *testing.T) {
	long := "1\r\n2\r\n3\r\n4"
	paste := func(s string) []byte { return []byte("\x1b[200~" + s + "\x1b[201~") }
	p := &pane{}
	kept := func() []string { return (&promptPane{p: p}).Pasted() }
	p.notePasted(paste(long))
	p.notePasted(paste("short"))
	p.notePasted([]byte("\x1b\r")) // a line break
	p.notePasted([]byte("\x1b[A"))
	if got := kept(); !slices.Equal(got, []string{"1\n2\n3\n4"}) {
		t.Fatalf("kept %q", got)
	}
	for _, end := range []string{"\r", "\x03", "\x1b[13u"} {
		p.notePasted(paste(long))
		p.notePasted([]byte(end))
		if got := kept(); len(got) != 0 {
			t.Fatalf("after %q: %q", end, got)
		}
	}
	p.notePasted([]byte("\x1b[200~half"))
	p.notePasted(paste(long))
	if got := kept(); got != nil {
		t.Fatalf("after half a paste: %q", got)
	}
	p.pastes.forget()
	for range maxPastes + 1 {
		p.notePasted(paste(long))
	}
	if got := kept(); got != nil {
		t.Fatalf("too many: %d", len(got))
	}
	p.pastes.forget()
	for range 8 {
		p.notePasted(paste(strings.Repeat("x", maxPrompt)))
	}
	if p.pastes.size > maxPastedBytes || kept()[0] != "" {
		t.Fatalf("size %d", p.pastes.size)
	}
	p.pastes.end()
	p.notePasted(paste(long))
	if got := kept(); len(got) != 0 {
		t.Fatalf("after the end: %q", got)
	}
}
