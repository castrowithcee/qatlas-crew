package server

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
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
	if got := step(api.CopyFind, "first"); got != (api.CopyResult{Found: true, Index: 1, Total: 1}) {
		t.Errorf("search: %+v", got)
	}
	marked := func(want bool) {
		t.Helper()
		testutil.WaitFor(t, deadline, "the marks of the search", func() bool {
			c.mu.Lock()
			defer c.mu.Unlock()
			return slices.ContainsFunc(c.views[pane].Screen().Cells, func(x proto.Cell) bool {
				return x.Attrs&proto.AttrCurrentMatch != 0
			}) == want
		})
	}
	marked(true)
	step(api.CopyFind, "")
	marked(false)
	if step(api.CopyFind, "nothing").Found {
		t.Error("found nothing")
	}
	cursor(0)
	step(api.CopySelectLines, "")
	if got := step(api.CopyYank, "").Text; got != "first line" {
		t.Errorf("copied %q", got)
	}
	cursor(2) // the mode is left, the cursor is that of the program
	c.wantCode(api.CodeInvalid, api.MethodPaneCopyMode, api.PaneCopy{Pane: pane, Do: "dance"})
}

func TestScrollbackInTheEditor(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(self, " ") {
		t.Skip("the test program has a space in its path")
	}
	_, fake, c, term, pane := onePane(t)
	term.print(t, "kept output\r\n")
	c.waitScreen(pane, "kept output")
	ask := func() (out api.ScrollbackEditing) {
		c.must(api.MethodPaneEditScrollback, api.PaneScrollback{Pane: pane, Focus: true}, &out)
		return out
	}
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "")
	if got := ask(); got.Pane != "" || got.Reason == "" {
		t.Errorf("no editor: %+v", got)
	}
	t.Setenv("EDITOR", self)
	got := ask()
	if got.Pane == "" {
		t.Fatalf("%+v", got)
	}
	command := fake.next(t).opts.Command
	if len(command) != 2 || command[0] != self || !filepath.IsAbs(command[1]) {
		t.Fatalf("command %q", command)
	}
	if b, err := os.ReadFile(command[1]); err != nil || !strings.HasPrefix(string(b), "kept output") {
		t.Errorf("%q %v", b, err)
	}
	c.must(api.MethodPaneClose, api.Target{ID: got.Pane}, nil)
	testutil.WaitFor(t, deadline, "the file to go", func() bool {
		_, err := os.Stat(command[1])
		return os.IsNotExist(err)
	})
}
