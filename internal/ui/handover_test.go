package ui

import (
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/ui/look"
)

// plainEditor has no colors, for which a library starts a clock that would never end in a bubble.
func plainEditor(t *testing.T) *tui.Editor {
	t.Helper()
	keys, ids := look.EditorKeys()
	translator, err := tui.NewTranslator(i18n.English, i18n.Catalogs[tui.TextID]{}, keys)
	if err != nil {
		t.Fatal(err)
	}
	e, err := tui.NewEditor(tui.EditorSpec{Keys: ids}, keys, translator)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// left lets the server here go like one that hands over: it tells, and ends the connection.
func (f *fleet) left() {
	f.servers[""].HandOver()
	f.settle()
	f.servers[""].Close()
	f.settle()
}

func TestHandoverEndsTheInterface(t *testing.T) {
	for _, targets := range [][]string{nil, {"one"}} {
		inBubble(t, func(t *testing.T) {
			f := newFleet(t, targets...)
			f.opened().work = WorkPending
			f.servers[""].HandOver()
			f.settle()
			if f.model.done {
				t.Fatal("the end does not wait for unsaved work")
			}
			f.areas[0].work = WorkStored
			f.send(wakeMsg{})
			if !f.model.done || !errors.Is(f.model.err, ErrHandover) {
				t.Errorf("done %t, %v", f.model.done, f.model.err)
			}
		})
	}
}

// Work that is nowhere but here keeps the interface, which goes on with the next server.
func TestHandoverKeepsUnsavedText(t *testing.T) {
	tests := map[string]func(*fleet){
		"work at risk": func(f *fleet) { f.opened().work = WorkAtRisk },
		"never stored": func(f *fleet) { f.opened().work = WorkPending },
		"prompt": func(f *fleet) {
			w := f.model.addPrompt(firstPane)
			w.insert, w.editor = true, plainEditor(f.t)
			f.model.relayout()
			f.send(keys("h", "i")...)
		},
	}
	for name, begin := range tests {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				f := fleetWith(t, true)
				begin(f)
				f.refuse[""] = errors.New("not yet")
				f.left()
				if name == "never stored" { // the area answers so once its request has failed
					f.areas[0].work = WorkAtRisk
				}
				f.send(wakeMsg{})
				if f.model.done || !f.model.away() || f.model.pop != nil {
					t.Fatalf("done %t with %v, away %t, a question %t", f.model.done, f.model.err, f.model.away(), f.model.pop != nil)
				}
				delete(f.refuse, "")
				f.pass(5 * time.Second)
				if f.model.done || f.model.away() || len(f.areas) == 1 && f.areas[0].client != f.model.client.Client || len(f.areas) > 1 {
					t.Fatal("the interface does not go on with the next server")
				}
				if name == "prompt" {
					if w := f.model.prompt(); w == nil || !w.modified() {
						t.Error("the prompt is gone")
					}
				}
				f.endsWithoutAWord()
			})
		})
	}
}

// endsWithoutAWord checks that a later end of the connection is one again.
func (f *fleet) endsWithoutAWord() {
	f.t.Helper()
	f.servers[""].Close()
	f.settle()
	if !f.model.done || !errors.Is(f.model.err, client.ErrClosed) {
		f.t.Errorf("done %t, %v", f.model.done, f.model.err)
	}
}

// The machine that shows matters as little as what the user is about to do.
func TestHandoverBesideOtherMachines(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.goTo("one")
		f.servers["one"].HandOver() // not of the session here
		f.settle()
		if f.model.done {
			t.Fatal("the session of another machine ended the interface")
		}
		f.left()
		if !f.model.done || !errors.Is(f.model.err, ErrHandover) || f.model.machine.now.ID == machines.Own {
			t.Errorf("done %t, %v", f.model.done, f.model.err)
		}
	})
}

func TestHandoverOfASingleClient(t *testing.T) {
	f := start(t, wide, 12, panes)
	f.server.HandOver()
	f.server.Close()
	for !f.model.done {
		<-f.model.wake()
		f.send(wakeMsg{})
	}
	if !errors.Is(f.model.err, ErrHandover) {
		t.Error(f.model.err)
	}
}

func TestRenewedServerIsSaid(t *testing.T) {
	f := start(t, wide, 24, panes)
	f.model.side.Renewed = "Updated to v1.1.0. All programs keep running."
	f.send(tea.WindowSizeMsg{Width: wide, Height: 24})
	if !f.model.hint.shows || f.model.hint.text != "Updated to v1.1.0. All programs keep running." {
		t.Errorf("hint %+v", f.model.hint)
	}
	f.send(copiedMsg{f.model.hint.n})
	f.send(tea.WindowSizeMsg{Width: wide, Height: 25})
	if f.model.hint.shows {
		t.Error("it is said again")
	}

	f.model.side.NotRenewed = "The server is still of version v1.0.0: why"
	if got := f.model.noticeText(); got != "The server is still of version v1.0.0: why" {
		t.Errorf("notice %q", got)
	}
	f.model.closeNotice()
	if got := f.model.noticeText(); got != "" {
		t.Errorf("notice %q after closing it", got)
	}
}

func TestRenewedServersElsewhereAreSaid(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one", "two")
		f.model.side.Renewals = &Renewals{}
		busy := session.Renewal{Version: "v1.0.0", Kept: "a command runs\nthere"}
		const one, two = "The server on one is still of version v1.0.0: a command runs there", "The server on two is still of version v1.0.0: a command runs there"
		says := func(machine string, r session.Renewal, notice string) {
			t.Helper()
			f.model.side.Renewals.Add(machine, r)
			f.send(wakeMsg{})
			if got := f.model.side.NotRenewed; got != notice {
				t.Errorf("notice %q, want %q", got, notice)
			}
		}
		says("one", busy, one)
		says("two", busy, one+"\n"+two)
		f.model.closeNotice()
		says("one", busy, "") // a connection that came back
		says("two", session.Renewal{Version: "v1.0.0", Kept: "other"}, "The server on two is still of version v1.0.0: other")
		if f.model.hint.shows {
			t.Errorf("hint %+v", f.model.hint)
		}
		says("two", session.Renewal{Version: "v1.1.0"}, "")
		if got := f.model.hint; !got.shows || got.text != "Updated the server on two to v1.1.0. All programs keep running." {
			t.Errorf("hint %+v", got)
		}
		says("two", busy, two) // it may be old again
		f.model.closeNotice()
		f.model.side.Renewals.Tell(NotUpdated("one", errors.New("the line\x1b broke")))
		f.send(wakeMsg{})
		if got, want := f.model.side.NotRenewed, "qcrew on one was not updated, the connection uses what is there: the line broke"; got != want {
			t.Errorf("notice %q, want %q", got, want)
		}
	})
}
