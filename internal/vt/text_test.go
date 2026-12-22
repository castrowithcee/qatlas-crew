package vt

import (
	"strings"
	"testing"
)

func TestTextLeavesTheViewAlone(t *testing.T) {
	e, err := New(20, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.Write([]byte("one\r\ntwo\r\nthree\r\nfour\r\nfive\r\nsix"))
	if _, err := e.Screen(); err != nil {
		t.Fatal(err)
	}
	e.SetScrollOffset(2)
	before := e.ScrollInfo()
	screen, err := e.Text(false, false)
	if err != nil {
		t.Fatal(err)
	}
	all, err := e.Text(true, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimRight(screen, "\n") != "three\nfour\nfive\nsix" || !strings.HasPrefix(all, "one\ntwo\n") {
		t.Errorf("screen %q, all %q", screen, all)
	}
	if after := e.ScrollInfo(); after != before {
		t.Errorf("the view moved from %+v to %+v", before, after)
	}
}
