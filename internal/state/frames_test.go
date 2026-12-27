package state

import (
	"encoding/json"
	"testing"
)

func TestFraming(t *testing.T) {
	r := Rect{0, 0, 20, 10}
	for raw, want := range map[string]Rect{
		`{}`: r, `{"borders":"always"}`: {1, 1, 18, 8},
		// from older servers
		`{"borders":"off"}`: r, `{"no_gaps":true}`: r, `{"borders":"always","no_outer":true}`: r,
	} {
		var f Framing
		mustOK(t, json.Unmarshal([]byte(raw), &f))
		if got := f.Inner(r); got != want {
			t.Errorf("%s leaves %+v", raw, got)
		}
	}
	if got := (Framing{Borders: FrameAlways}).Inner(Rect{3, 4, 1, 0}); got != (Rect{4, 5, 0, 0}) {
		t.Errorf("a tiny pane has %+v", got)
	}
}
