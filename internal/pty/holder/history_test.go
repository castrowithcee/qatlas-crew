package holder

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/pty"
)

func grid(s pty.Size) string { return fmt.Sprintf("{%d %d}", s.Cols, s.Rows) }

// steps renders a replay as text: output as is, sizes in brackets.
func (r *Replay) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s@%d%s", r.State, r.Pos, grid(r.Size))
	if r.Lost > 0 {
		fmt.Fprintf(&b, " lost %d", r.Lost)
	}
	b.WriteString(":")
	for _, s := range r.Steps {
		if s.Data != nil {
			b.Write(s.Data)
		} else {
			b.WriteString(grid(s.Size))
		}
	}
	return b.String()
}

func TestHistory(t *testing.T) {
	a, b, c := pty.Size{Cols: 1, Rows: 1}, pty.Size{Cols: 2, Rows: 2}, pty.Size{Cols: 3, Rows: 3}
	add := func(s string) func(*history) error {
		return func(h *history) error { h.append([]byte(s)); return nil }
	}
	size := func(s pty.Size) func(*history) error {
		return func(h *history) error { h.resize(s); return nil }
	}
	save := func(pos uint64, size pty.Size) func(*history) error {
		return func(h *history) error { return h.checkpoint(pos, []byte("S"), size) }
	}
	for name, tt := range map[string]struct {
		do   []func(*history) error
		want string
	}{
		"empty":              {nil, "@0{1 1}:"},
		"sizes in place":     {[]func(*history) error{size(b), add("one"), size(c), add("two"), size(a)}, "@0{1 1}:{2 2}one{3 3}two{1 1}"},
		"last size counts":   {[]func(*history) error{add("one"), size(b), size(c)}, "@0{1 1}:one{3 3}"},
		"overflow":           {[]func(*history) error{add("0123456789"), size(b), add("abcdef")}, "@0{1 1} lost 8:89{2 2}abcdef"},
		"overflow over size": {[]func(*history) error{add("01"), size(b), add("23456789abcdef")}, "@0{1 1} lost 8:{2 2}89abcdef"},
		"checkpoint":         {[]func(*history) error{add("one"), save(3, a), add("two")}, "S@3{1 1}:two"},
		"checkpoint behind":  {[]func(*history) error{add("one"), size(b), add("two"), save(2, b)}, "S@2{2 2}:etwo"},
		"size on its way":    {[]func(*history) error{add("one"), size(b), add("two"), save(2, a)}, "S@2{1 1}:e{2 2}two"},
		"overflow after checkpoint": {
			[]func(*history) error{add("one"), save(3, a), add("0123456789abcdef")}, "S@3{1 1} lost 8:89abcdef",
		},
		"checkpoint before the gap": {
			[]func(*history) error{add("0123456789abcdef"), save(2, a)}, "S@2{1 1} lost 6:89abcdef",
		},
		"forget": {[]func(*history) error{add("one"), save(1, a), size(b), func(h *history) error { h.forget(); return nil }, add("two")}, "@0{2 2} lost 3:two"},
	} {
		h := newHistory(8, a)
		for _, do := range tt.do {
			if err := do(&h); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
		if got := h.replay().String(); got != tt.want {
			t.Errorf("%s: %s, want %s", name, got, tt.want)
		}
	}
}

func TestHistoryRefusesPositions(t *testing.T) {
	h := newHistory(8, pty.Size{Cols: 1, Rows: 1})
	h.append([]byte("0123"))
	if err := h.checkpoint(2, []byte("S"), h.size); err != nil {
		t.Fatal(err)
	}
	before := h.replay()
	for _, pos := range []uint64{1, 5} {
		if err := h.checkpoint(pos, []byte("T"), h.size); !errors.Is(err, ErrPosition) {
			t.Errorf("%d: %v", pos, err)
		}
	}
	if after := h.replay(); !reflect.DeepEqual(before, after) {
		t.Errorf("a refused checkpoint changed the history: %v", after)
	}
}

func TestHistoryStaysBounded(t *testing.T) {
	h := newHistory(1000, pty.Size{Cols: 1, Rows: 1})
	for i := range 10 * maxResizes {
		h.append([]byte("0123456"))
		h.resize(pty.Size{Cols: uint16(i%7 + 1), Rows: 1})
		if len(h.data) > 1250 || len(h.resizes) > maxResizes {
			t.Fatalf("%d bytes and %d sizes", len(h.data), len(h.resizes))
		}
	}
	h = newHistory(1<<20, pty.Size{Cols: 1, Rows: 1})
	for i := range 2 * maxResizes {
		h.append([]byte("x"))
		h.resize(pty.Size{Cols: uint16(i%7 + 1), Rows: 1})
	}
	if len(h.resizes) != maxResizes || len(h.replay().text()) != 2*maxResizes {
		t.Fatalf("%d sizes, %d bytes", len(h.resizes), len(h.data))
	}
}
