package ui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/state"
)

const notice = "The saved session could not be read. An older state was restored. " +
	"A copy is in /home/someone/.qatlas/crew/state/main/unreadable."

// noticeShown returns the text of the notice on the screen.
func (f *fixture) noticeShown() string {
	f.t.Helper()
	f.settle()
	_, lines := f.model.noticeBox(f.model.layout().panes)
	return strings.Join(lines, " ")
}

func TestNoticeOnTheScreen(t *testing.T) {
	for name, width := range map[string]int{"notice": 100, "notice_narrow": 40} {
		f := start(t, width, 16, panes)
		f.show(f.paneIDs()[0], cursorAt(1, 1), "left", "pane")
		f.server.Notify(notice)
		f.snapshot(name)
		f.server.Notify("")
		if got := f.noticeShown(); got != "" {
			t.Errorf("shows %q after it is over", got)
		}
	}
}

func TestNoticeStaysClosedUntilItChanges(t *testing.T) {
	f := start(t, left+60, 12, onePane)
	f.server.Notify("trouble")
	if got := f.noticeShown(); got != "trouble" {
		t.Fatalf("shows %q", got)
	}
	r, _ := f.model.noticeBox(f.model.layout().panes)
	f.click(r.X+r.Width-2-left, r.Y-2)
	if got := f.noticeShown(); got != "" {
		t.Errorf("shows %q after closing", got)
	}
	f.want() // the click is not for the program
	f.server.Change(func(s *state.Session) { s.NewSpace("other", "") })
	if got := f.noticeShown(); got != "" {
		t.Errorf("shows %q after another change", got)
	}
	f.server.Notify("more trouble")
	if got := f.noticeShown(); got != "more trouble" {
		t.Errorf("shows %q instead of the new text", got)
	}
	f.click(r.X+r.Width-2-left, r.Y-2)
	f.server.Notify("")
	f.settle()
	f.server.Notify("more trouble")
	if got := f.noticeShown(); got != "more trouble" {
		t.Errorf("shows %q when the trouble is back", got)
	}
}

func TestNoticeIsCleanAndLeavesRoom(t *testing.T) {
	f := start(t, 20, 9, onePane)
	f.server.Notify("\x1b[2Ja\u202eb\n\n" + strings.Repeat("漢字/", 60))
	f.settle()
	r, lines := f.model.noticeBox(f.model.layout().panes)
	if len(lines) != 3 || lines[0] != "[2Jab" || !strings.HasSuffix(lines[2], "…") || r.X < 0 || r.Height != 3 {
		t.Errorf("got %q in %v", lines, r)
	}
	f.snapshot("notice_long")
}
