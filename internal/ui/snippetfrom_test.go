package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// selfSelecting is a pane whose program takes the mouse, with a clipboard that holds
// board and counts how often it is read.
func selfSelecting(t *testing.T, board string) (*fixture, state.ID, *int) {
	t.Helper()
	f, _, id := snipping(t, 60, 40, someSnippets)
	screen := clienttest.Screen(60, 38, "some output")
	screen.Mouse = proto.MouseButtons
	f.server.Show(id, screen)
	testutil.WaitFor(t, deadline, "the screen", func() bool {
		f.send(wakeMsg{})
		s := f.client.Screen(id)
		return s != nil && s.Mouse != proto.MouseOff
	})
	reads := new(int)
	f.model.texts.read = func() string { *reads++; return board }
	return f, id, reads
}

// programCopies lets the program in a pane copy text.
func (f *fixture) programCopies(id state.ID, text string) {
	f.t.Helper()
	f.server.Copy(id, text)
	testutil.WaitFor(f.t, deadline, "the copy", func() bool {
		f.send(wakeMsg{})
		return f.model.texts.copied == text
	})
	f.wantCopies(text)
}

func (f *fixture) wantFrom(id state.ID, text, note string) {
	f.t.Helper()
	f.model.saveSelection(id)
	f.send(wakeMsg{})
	f.settle()
	if got := f.form(); got.body() != text || got.msgs[partText].text != note {
		f.t.Errorf("the form holds %q and says %q, want %q and %q", got.body(), got.msgs[partText].text, text, note)
	}
}

func TestSaveWhatTheProgramCopied(t *testing.T) {
	for name, board := range map[string]string{"clipboard": "make all\n", "no clipboard": ""} {
		t.Run(name, func(t *testing.T) {
			f, id, _ := selfSelecting(t, board)
			f.programCopies(id, "make all\r\n")
			f.wantFrom(id, "make all", fromProgram)
		})
	}
}

func TestCopyInAnotherApplicationIsNewer(t *testing.T) {
	f, id, _ := selfSelecting(t, "copied in a browser")
	f.programCopies(id, "make all")
	f.wantFrom(id, "copied in a browser", fromClipboard)

	f, _, id = snipping(t, 60, 40, someSnippets)
	f.model.texts.read = func() string { return "copied in a browser" }
	f.programCopies(id, "make all")
	f.wantFrom(id, "", "")
}

func TestProgramCopyIsOutdated(t *testing.T) {
	for name, then := range map[string]func(*fixture){
		"another pane": func(f *fixture) { f.programCopies("elsewhere", "other") },
		"a copy here": func(f *fixture) {
			f.model.clip = "other"
			f.send(wakeMsg{})
			f.wantCopies("other")
		},
		"a paste": func(f *fixture) { f.send(tea.PasteMsg{Content: "other"}) },
	} {
		t.Run(name, func(t *testing.T) {
			f, id, _ := selfSelecting(t, "")
			f.programCopies(id, "make all")
			then(f)
			f.settle()
			f.wantFrom(id, "", noClipboard)
		})
	}
}

func TestProgramCopyNeedsItsConnection(t *testing.T) {
	f, id, _ := selfSelecting(t, "on the clipboard")
	f.programCopies(id, "make all")
	f.model.texts.program.of = nil // as that of a connection before
	f.wantFrom(id, "on the clipboard", fromClipboard)
}

func TestSaveFromTheClipboard(t *testing.T) {
	f, id, reads := selfSelecting(t, "make all\n")
	f.wantFrom(id, "make all", fromClipboard)
	if *reads != 1 || f.form().modified() || f.form().secretAt() != "" {
		t.Errorf("read %d times, modified %v, warning at %q", *reads, f.form().modified(), f.form().secretAt())
	}
}

func TestSaveWithUnreadableClipboard(t *testing.T) {
	f, id, _ := selfSelecting(t, "")
	f.model.texts.copied = "copied here before"
	f.wantFrom(id, "", noClipboard)
}

func TestSecretIsToldAtOnce(t *testing.T) {
	secret := "export " + "API_" + "KEY=" + strings.Repeat("a1", 12)
	for name, copies := range map[string]bool{"copied": true, "clipboard": false} {
		t.Run(name, func(t *testing.T) {
			f, id, _ := selfSelecting(t, secret)
			note := fromClipboard
			if copies {
				f.programCopies(id, secret)
				note = fromProgram
			}
			f.wantFrom(id, secret, note)
			if f.form().secretAt() == "" {
				t.Error("no warning")
			}
		})
	}
}

func TestClipboardIsNotReadWithoutAMouseProgram(t *testing.T) {
	f, _, id := snipping(t, 60, 40, someSnippets)
	f.model.texts.read = func() string { t.Error("the clipboard was read"); return "" }
	f.wantFrom(id, "", "")
}

func TestSelectionHereGoesFirst(t *testing.T) {
	f, _, id := marked(t)
	f.programCopies(id, "copied by the program")
	f.wantFrom(id, markedText, "")
}
