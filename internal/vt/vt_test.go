package vt

import (
	"fmt"
	"testing"

	"go.mitchellh.com/libghostty"
)

func TestTerminalRoundTrip(t *testing.T) {
	term, err := libghostty.NewTerminal(libghostty.WithSize(80, 24))
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()

	if _, err := fmt.Fprintf(term, "Hello, \x1b[1;32mworld\x1b[0m!\r\n"); err != nil {
		t.Fatal(err)
	}
	f, err := libghostty.NewFormatter(term,
		libghostty.WithFormatterFormat(libghostty.FormatterFormatPlain),
		libghostty.WithFormatterTrim(true))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	got, err := f.FormatString()
	if err != nil {
		t.Fatal(err)
	}
	if got != "Hello, world!" {
		t.Fatalf("screen text = %q, want %q", got, "Hello, world!")
	}
}

func TestVersion(t *testing.T) {
	if Version() == "" {
		t.Fatal("empty version")
	}
}
