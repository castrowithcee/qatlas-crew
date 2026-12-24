// Cases follow herdr (src/client/attach.rs and src/client/terminal_sessions.rs),
// Copyright herdr contributors, licensed under the Apache License 2.0. See
// THIRD_PARTY_NOTICES.md.

package cli

import (
	"reflect"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

func TestAttachKeys(t *testing.T) {
	input := func(s string) attachStep {
		return attachStep{api.MethodTerminalInput, api.TerminalInput{Data: []byte(s)}}
	}
	detach := attachStep{}
	tests := []struct {
		name string
		in   []string
		want []attachStep
	}{
		{"prefix q detaches", []string{"\x02", "q"}, []attachStep{detach}},
		{"text before detaching", []string{"ab\x02qcd"}, []attachStep{input("ab"), detach}},
		{"double prefix", []string{"\x02", "\x02"}, []attachStep{input("\x02")}},
		{"prefix before another key", []string{"\x02", "x"}, []attachStep{input("\x02x")}},
		{"prefix before a paste", []string{"\x02", "\x1b[200~q\x1b[201~"},
			[]attachStep{input("\x02"), input("\x1b[200~q\x1b[201~")}},
		{"paste in pieces", []string{"\x1b[200~a", "\x02q\x1b[201~"}, []attachStep{input("\x1b[200~a\x02q\x1b[201~")}},
		{"escape alone", []string{"\x1b"}, []attachStep{input("\x1b")}},
		{"page up", []string{"\x1b[5~"}, []attachStep{{api.MethodTerminalScroll,
			api.TerminalScroll{Direction: api.Up, Lines: 23, Source: api.ScrollPageKey}}}},
		{"wheel", []string{"\x1b[<65;4;", "2M"}, []attachStep{{api.MethodTerminalScroll,
			api.TerminalScroll{Direction: api.Down, Lines: 3, Col: 3, Row: 1}}}},
		{"ctrl click and release", []string{"\x1b[<16;1;1M\x1b[<16;1;1m"}, []attachStep{
			{api.MethodTerminalMouse, api.TerminalMouse{Button: api.ButtonLeft, Mods: api.ModCtrl}},
			{api.MethodTerminalMouse, api.TerminalMouse{Action: api.MouseRelease, Button: api.ButtonLeft, Mods: api.ModCtrl}},
		}},
		{"prefix before a mouse report", []string{"\x02", "\x1b[<35;1;1M"}, []attachStep{input("\x02"),
			{api.MethodTerminalMouse, api.TerminalMouse{Action: api.MouseMotion, Button: api.ButtonNone}}}},
	}
	for _, tt := range tests {
		var keys attachInput
		var got []attachStep
		for _, in := range tt.in {
			got = append(got, keys.feed([]byte(in), 24)...)
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

func TestControlLines(t *testing.T) {
	tests := []struct {
		line   string
		method string
		params any
		err    string
	}{
		{`{"type":"terminal.input","text":"hi"}`, api.MethodTerminalInput, api.TerminalInput{Data: []byte("hi")}, ""},
		{`{"type":"terminal.input","bytes":"G1tB"}`, api.MethodTerminalInput, api.TerminalInput{Data: []byte("\x1b[A")}, ""},
		{`{"type":"terminal.input"}`, "", nil, ""},
		{`{"type":"terminal.input","text":"a","bytes":"YQ=="}`, "", nil, "not both"},
		{`{"type":"terminal.input","bytes":"*"}`, "", nil, "invalid terminal.input bytes"},
		{`{"type":"terminal.resize","cols":90,"rows":30,"cell_width_px":8,"cell_height_px":16}`,
			api.MethodTerminalResize, api.Size{Cols: 90, Rows: 30, Cell: state.Cell{Width: 8, Height: 16}}, ""},
		{`{"type":"terminal.resize","cols":0,"rows":30}`, "", nil, "greater than 0"},
		{`{"type":"terminal.scroll","direction":"up","lines":3}`, api.MethodTerminalScroll,
			api.TerminalScroll{Direction: api.Up, Lines: 3}, ""},
		{`{"type":"terminal.scroll","direction":"down","lines":2,"source":"page_key","column":4,"row":5,"modifiers":2}`,
			api.MethodTerminalScroll, api.TerminalScroll{
				Direction: api.Down, Lines: 2, Source: api.ScrollPageKey, Col: 4, Row: 5, Mods: api.ModCtrl}, ""},
		{`{"type":"terminal.scroll","direction":"up","lines":0}`, "", nil, "greater than 0"},
		{`{"type":"terminal.mouse","action":"down","column":1,"row":2}`, api.MethodTerminalMouse,
			api.TerminalMouse{Button: api.ButtonLeft, Col: 1, Row: 2}, ""},
		{`{"type":"terminal.mouse","action":"move","column":1,"row":2}`, api.MethodTerminalMouse,
			api.TerminalMouse{Action: api.MouseMotion, Col: 1, Row: 2}, ""},
		{`{"type":"terminal.mouse","action":"down"}`, "", nil, "needs action"},
		{`{"type":"terminal.release"}`, api.MethodTerminalRelease, nil, ""},
		{`{"type":"nope"}`, "", nil, "unknown type"},
		{`nope`, "", nil, "invalid json command"},
	}
	for _, tt := range tests {
		method, params, err := controlRequest([]byte(tt.line))
		if tt.err != "" {
			if err == nil || !strings.Contains(err.Error(), tt.err) {
				t.Errorf("%s: error %v", tt.line, err)
			}
			continue
		}
		if err != nil || method != tt.method || !reflect.DeepEqual(params, tt.params) {
			t.Errorf("%s: %s %+v, %v", tt.line, method, params, err)
		}
	}
}

func TestPainter(t *testing.T) {
	cells := make([]proto.Cell, 6)
	cells[0] = proto.Cell{Text: "a", Attrs: proto.AttrBold, Fg: proto.Color{Kind: proto.ColorIndexed, A: 2}}
	cells[1] = proto.Cell{Text: "中", Attrs: proto.AttrWide}
	screen := &proto.Screen{Cols: 3, Rows: 2, Cells: cells, Status: proto.Status{Cursor: proto.Cursor{Visible: true}}}
	p := &painter{cols: 4, rows: 2, screen: screen}
	b, full := p.paint()
	want := "\x1b[?2026h\x1b[?25l\x1b[m\x1b[2J\x1b[1;1H\x1b[0;1;38;5;2ma\x1b[0m中 \x1b[m" +
		"\x1b[2;1H    \x1b[m\x1b[1;1H\x1b[2 q\x1b[?25h\x1b[?2026l"
	if !full || string(b) != want {
		t.Errorf("first: %v %q", full, b)
	}
	if b, _ := p.paint(); b != nil {
		t.Errorf("unchanged: %q", b)
	}
	cells[3] = proto.Cell{Text: "z"}
	b, full = p.paint()
	if full || !strings.Contains(string(b), "\x1b[2;1Hz   ") || strings.Contains(string(b), "\x1b[1;1H\x1b[0;1") {
		t.Errorf("one line: %v %q", full, b)
	}
	p.resize(2, 1) // a wide cell that does not fit stays blank
	if b, full = p.paint(); !full || !strings.Contains(string(b), "a\x1b[0m \x1b[m") {
		t.Errorf("smaller: %v %q", full, b)
	}
}
