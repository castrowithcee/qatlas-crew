package server

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/vt"
)

func TestCopyMotionsMatchTheEmulator(t *testing.T) {
	first, ok1 := copyMotion(api.CopyMotions[0])
	last, ok2 := copyMotion(api.CopyMotions[len(api.CopyMotions)-1])
	if !ok1 || !ok2 || first != vt.MoveLeft || last != vt.MoveBigWordEnd {
		t.Errorf("%v %v: %d %d", ok1, ok2, first, last)
	}
}

func TestCopyMode(t *testing.T) {
	_, _, c, term, pane := onePane(t)
	term.print(t, "first line\r\nsecond line\r\nthird")
	c.waitScreen(pane, "third")
	step := func(do, text string) (out api.CopyResult) {
		c.must(api.MethodPaneCopyMode, api.PaneCopy{Pane: pane, Do: do, Text: text, Backward: true}, &out)
		return out
	}
	cursor := func(row uint16) {
		t.Helper()
		c.waitScreenStatus(pane, "the copy cursor", func(s proto.Status) bool { return s.Cursor.Y == row })
	}
	step(api.CopyStart, "")
	cursor(2)
	step("up", "")
	cursor(1)
	if !step(api.CopyFind, "first").Found || step(api.CopyFind, "nothing").Found {
		t.Error("search")
	}
	cursor(0)
	step(api.CopySelectLines, "")
	if got := step(api.CopyYank, "").Text; got != "first line" {
		t.Errorf("copied %q", got)
	}
	cursor(2) // the mode is left, the cursor is that of the program
	c.wantCode(api.CodeInvalid, api.MethodPaneCopyMode, api.PaneCopy{Pane: pane, Do: "dance"})
}
