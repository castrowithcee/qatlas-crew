package proto

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func exampleLinks() *Screen {
	a, b := "https://example.invalid/a;b", "file://host.invalid/tmp/x%20y"
	return &Screen{
		Pane: "p-1", Revision: 3, Cols: 2, Rows: 2,
		Cells: []Cell{{Text: "a", Link: a}, {Text: "b", Link: a}, {Text: "c", Link: b}, {Link: a}},
	}
}

func TestScreenLinkExample(t *testing.T) {
	payload, err := EncodeScreen(exampleLinks())
	if err != nil {
		t.Fatal(err)
	}
	file := example(t, "screen_links.hex", hexDump(frameBytes(t, FrameScreen, payload)))
	_, p, err := ReadFrame(bytes.NewReader(unhex(t, file)))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := DecodeScreen(p); err != nil || !reflect.DeepEqual(got, exampleLinks()) {
		t.Errorf("decoded %+v, err %v", got, err)
	}
}

func TestSafeLink(t *testing.T) {
	for url, want := range map[string]bool{
		"https://example.invalid/a;b?c=d": true, "file://host.invalid/x": true,
		"": false, "http://a/\x1b]0;t": false, "http://a/\x07": false, "http://a/\u009c": false,
		"http://a/\x7f": false, "http://a/\n": false, "http://a/ü": false,
		"http://a/" + strings.Repeat("x", MaxLinkLen): false,
	} {
		if SafeLink(url) != want {
			t.Errorf("SafeLink(%q) = %v", url, !want)
		}
	}
}

func TestLinksBeyondTheLimitsAreDropped(t *testing.T) {
	for name, url := range map[string]func(i int) string{
		"number": func(i int) string { return fmt.Sprintf("http://a/%d", i) },
		"bytes":  func(i int) string { return fmt.Sprintf("http://a/%d/%s", i, strings.Repeat("x", 2000)) },
	} {
		s := &Screen{Pane: "p", Revision: 1, Cols: MaxLinks + 10, Rows: 1, Cells: make([]Cell, MaxLinks+10)}
		for i := range s.Cells {
			s.Cells[i].Link = url(i)
		}
		b, err := EncodeScreen(s)
		if err != nil {
			t.Fatal(name, err)
		}
		got, err := DecodeScreen(b)
		if err != nil {
			t.Fatal(name, err)
		}
		n, total := 0, 0
		for _, c := range got.Cells {
			if c.Link != "" {
				n, total = n+1, total+len(c.Link)
			}
		}
		if n == 0 || n > MaxLinks || total > MaxLinkBytes || got.Cells[MaxLinks+9].Link != "" {
			t.Errorf("%s: %d links of %d bytes", name, n, total)
		}
	}
}

func TestBadLinksAreRefused(t *testing.T) {
	s := exampleLinks()
	s.Cells[0].Link = "http://a/\x1b"
	if _, err := EncodeScreen(s); !errors.Is(err, ErrBadScreen) {
		t.Errorf("encoding: %v", err)
	}
	good, err := EncodeScreen(exampleLinks())
	if err != nil {
		t.Fatal(err)
	}
	// A peer may send what this encoder would not.
	for name, change := range map[string][2]string{
		"escape": {"example.invalid", "example\x1binvalid"},
		"bell":   {"example.invalid", "example\x07invalid"},
		"c1":     {"example.invalid", "example\xc2\x9dnvalid"},
	} {
		bad := bytes.Replace(good, []byte(change[0]), []byte(change[1]), 1)
		if _, err := DecodeScreen(bad); !errors.Is(err, ErrBadScreen) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestMatchesNeedTheCapability(t *testing.T) {
	sent := func() *Screen {
		return &Screen{Pane: "p", Revision: 1, Cols: 2, Rows: 1,
			Cells: []Cell{{Text: "a", Attrs: AttrMatch}, {Text: "b", Attrs: AttrCurrentMatch | AttrBold}}}
	}
	for _, caps := range [][]string{nil, {CapScreenMatches}} {
		hello := Hello{Version: 1, MinVersion: 1, Capabilities: caps}
		cc, sc := connect(t, hello, hello)
		s, done := sent(), make(chan error, 1)
		go func() { done <- sc.conn.SendScreen(s) }()
		in, err := cc.conn.Recv()
		if err != nil || waitCh(t, done) != nil {
			t.Fatal(err)
		}
		want := sent()
		if caps == nil {
			want.Cells[0].Attrs, want.Cells[1].Attrs = 0, AttrBold
		}
		if !reflect.DeepEqual(in.Screen, want) || !reflect.DeepEqual(s, sent()) {
			t.Errorf("%v: got %+v, sent %+v", caps, in.Screen, s)
		}
	}
}

func TestLinksNeedTheCapability(t *testing.T) {
	for _, caps := range [][]string{nil, {CapScreenLinks}} {
		hello := Hello{Version: 1, MinVersion: 1, Capabilities: caps}
		cc, sc := connect(t, hello, hello)
		sent := make(chan error, 1)
		go func() { sent <- sc.conn.SendScreen(exampleLinks()) }()
		in, err := cc.conn.Recv()
		if err != nil || waitCh(t, sent) != nil {
			t.Fatal(err)
		}
		want := exampleLinks()
		if caps == nil {
			for i := range want.Cells {
				want.Cells[i].Link = ""
			}
		}
		if !reflect.DeepEqual(in.Screen, want) {
			t.Errorf("%v: got %+v", caps, in.Screen)
		}
	}
	cc, sc := connect(t, Hello{Version: 1, MinVersion: 1}, Hello{Version: 1, MinVersion: 1})
	payload, err := EncodeScreen(exampleLinks())
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = sc.conn.write(FrameScreen, payload) }()
	if _, err := cc.conn.Recv(); !errors.Is(err, ErrBadScreen) {
		t.Errorf("links without the capability: %v", err)
	}
}
