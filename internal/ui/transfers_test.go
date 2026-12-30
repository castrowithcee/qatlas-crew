package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// someArea is the way to the frame of the area that shows, or of one that no tab does.
func someArea(m *Model) areaHost {
	if a := m.activeArea(); a != nil {
		return areaHost{m, a}
	}
	return anArea(m)
}

func (f *fleet) host(do func(h areaHost)) {
	f.t.Helper()
	f.send(does(func(m *Model) { do(someArea(m)) }))
	f.settle()
}

// takes copies entries of the machine that shows, all below /srv.
func (f *fleet) takes(paths ...string) {
	f.t.Helper()
	var at []api.FilesAt
	for _, p := range paths {
		at = append(at, api.FilesAt{Root: "/srv", Path: p})
	}
	f.host(func(h areaHost) { h.CopyFiles(at) })
}

func (f *fleet) pastes(path string) {
	f.t.Helper()
	f.host(func(h areaHost) { h.PasteFiles(api.FilesAt{Root: "/srv", Path: path}, "") })
}

// has checks what is on a disk, "" for nothing.
func (f *fleet) has(target string, want map[string]string) {
	f.t.Helper()
	for p, w := range want {
		if got := f.disk(target).Has(p); got != w {
			f.t.Errorf("%q has %q at %s, want %q", target, got, p, w)
		}
	}
}

func (f *fleet) job() transfer.Job {
	f.t.Helper()
	all := f.model.transfers.jobs
	if len(all) == 0 {
		f.t.Fatal("no transfer")
	}
	return all[len(all)-1]
}

// apart checks that no connection for files is open any more.
func (f *fleet) apart() {
	f.t.Helper()
	f.settle()
	for i, c := range f.extras {
		if c.Send(&proto.Message{Kind: proto.KindRequest, ID: 1, Method: "x"}) == nil {
			f.t.Errorf("connection %d is still open", i)
		}
	}
}

// under is a fleet that is copying a file to one, which waits until release.
func under(t *testing.T, targets ...string) (f *fleet, release func()) {
	t.Helper()
	f, _ = among(t, targets...)
	return f, f.busy()
}

func (f *fleet) busy() (release func()) {
	f.t.Helper()
	f.disk("").Add("/srv/a.txt", "from here")
	f.takes("a.txt")
	f.goTo("one")
	release = f.disk("one").Hold()
	f.pastes("")
	return release
}

// olderFleet is newFleet with servers that do not copy within their machine by themselves.
func olderFleet(t *testing.T, targets ...string) *fleet {
	t.Helper()
	return fleetStarted(t, false, func(f *fleet, _ *Sidebar) {
		for _, target := range append(targets, "") {
			f.lacks[target] = []string{proto.CapFilesCopy}
		}
	}, targets...)
}

func TestCopyToAnotherMachineAndOn(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one", "two")
		f.disk("").Add("/srv/docs", clienttest.Folder)
		f.disk("").Add("/srv/docs/a.txt", "a")
		f.disk("").Add("/srv/docs/none", clienttest.Folder)
		f.disk("").Add("/srv/b.txt", "b")
		f.takes("docs", "b.txt")
		if f.model.hint.text != "2 copied, paste in any folder on any machine" || f.model.texts.copied != "/srv/docs\n/srv/b.txt" {
			t.Errorf("hint %q, clipboard %q", f.model.hint.text, f.model.texts.copied)
		}
		f.goTo("one")
		f.opened().take()
		f.pastes("")
		f.has("one", map[string]string{"/srv/docs/a.txt": "a", "/srv/docs/none": clienttest.Folder, "/srv/b.txt": "b"})
		if f.model.hint.text != "2 entries are there" || f.job().State != transfer.Done {
			t.Errorf("hint %q, %+v", f.model.hint.text, f.job())
		}
		if got := f.areas[len(f.areas)-1].take(); !slices.Equal(got, []string{"files arrived"}) {
			t.Errorf("the area got %q", got)
		}
		f.apart()

		f.disk("one").Add("/srv/docs/a.txt", "changed there")
		f.takes("docs")
		f.goTo("two")
		f.pastes("")
		f.has("two", map[string]string{"/srv/docs/a.txt": "changed there"})
		if f.model.hint.text != "docs is there" {
			t.Errorf("hint %q", f.model.hint.text)
		}
		f.apart()
	})
}

func TestNamesThatAreTaken(t *testing.T) {
	for _, c := range []struct {
		press, a, second string
		state            transfer.State
	}{
		{"Keep both", "old", "new", transfer.Done},
		{"Replace", "new", "", transfer.Done},
		{"Skip", "old", "", transfer.Done},
		{"Cancel", "old", "", transfer.Stopped},
		{"esc", "old", "", transfer.Stopped},
	} {
		t.Run(c.press, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				f := newFleet(t, "one", "two")
				f.disk("").Add("/srv/a.txt", "new")
				f.disk("one").Add("/srv/a.txt", "old")
				f.takes("a.txt")
				f.goTo("one")
				f.pastes("")
				f.says(`"a.txt" is there already`, "In /srv on one.", "What should happen with it?")
				f.sees("Copy waits for you", true)
				f.has("one", map[string]string{"/srv/a.txt": "old"})
				f.goTo("two") // the question is not about the machine that shows
				f.says(`"a.txt" is there already`)
				if c.press == "Keep both" {
					f.snapshot("transfer_taken")
				}
				if c.press == "esc" {
					f.send(keys("esc")...)
					f.settle()
				} else {
					f.presses(c.press)
				}
				f.has("one", map[string]string{"/srv/a.txt": c.a, "/srv/a.txt 2": c.second})
				if f.job().State != c.state || f.model.pop != nil {
					t.Errorf("%+v, window %T", f.job(), f.model.pop)
				}
				f.apart()
			})
		})
	}
}

// The question about names waits for whatever has the keyboard.
func TestTakenNamesWaitForOtherWindows(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := olderFleet(t, "one")
		f.disk("").Add("/srv/a", "a")
		f.disk("").Add("/srv/b", "b")
		f.takes("a", "b")
		f.send(does((*Model).showKeys))
		f.pastes("")
		if _, ok := f.model.pop.(*dialog); ok {
			t.Fatal("the question took the place of another window")
		}
		f.send(keys("esc")...)
		f.settle()
		f.says("2 entries are there already", "a", "b", "What should happen with them?")
		f.presses("Skip")
		if f.model.hint.text != "Nothing copied" {
			t.Errorf("hint %q", f.model.hint.text)
		}
	})
}

func TestEntriesThatFailAndTryAgain(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		for _, name := range []string{"/srv/a.txt", "/srv/con", "/srv/c\x1b.txt"} {
			f.disk("").Add(name, "x")
		}
		f.disk("one").Refuse("/srv/con", "Windows does not allow \x1b]0;this\anames")
		f.disk("one").Refuse("/srv/c\x1b.txt", "no room")
		f.takes("a.txt", "con", "c\x1b.txt")
		f.goTo("one")
		f.pastes("")
		if f.model.hint.text != "2 entries were not copied" || !f.model.hint.bad {
			t.Errorf("hint %+v", f.model.hint)
		}
		f.sees("Copy incomplete", true)
		f.on("status:" + statusTransfers)
		f.sees("Copy incomplete", false)
		f.sees("con: Windows does not allow ]0;thisnames", true)
		f.sees("c.txt: no room", true)
		f.snapshot("transfers_failed")

		f.disk("one").Refuse("/srv/con", "")
		f.disk("one").Refuse("/srv/c\x1b.txt", "")
		f.disk("one").Add("/srv/a.txt", "changed since")
		f.pass(time.Second)
		f.on("transfer:" + transferRetry)
		f.settle()
		f.has("one", map[string]string{"/srv/con": "x", "/srv/c\x1b.txt": "x", "/srv/a.txt": "changed since"})
		f.sees("3 of 3 entries", true)
		f.sees(transferRetry, false)
		f.on("transfer:" + transferForget)
		f.sees("Nothing is on its way.", true)
		f.send(keys("enter")...)
		if f.model.pop != nil {
			t.Error("enter did not close the window")
		}
	})
}

func TestTheConnectionBreaksOff(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, release := under(t, "one")
		_ = f.extras[len(f.extras)-1].Close()
		f.settle()
		release()
		if j := f.job(); j.State != transfer.Failed || f.model.hint.text != "Not copied: the connection to one has ended" {
			t.Errorf("%+v, hint %q", j, f.model.hint.text)
		}
		f.send(does((*Model).showTransfers))
		f.sees("Not finished: the connection to one has ended", true)
		f.send(keys("tab", "tab", "enter")...) // Remove, then Try again, after Close
		f.settle()
		f.has("one", map[string]string{"/srv/a.txt": "from here"})
		f.apart()
	})
}

func TestAServerThatCannotCopy(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.lacks["one"] = []string{proto.CapTransfer}
		f.servers["one"].Close()
		f.pass(5 * time.Second)
		f.disk("").Add("/srv/a.txt", "x")
		f.takes("a.txt")
		f.goTo("one")
		f.pastes("")
		f.says(outdatedTitle, "Copying files needs a newer version of qcrew.")
		if len(f.extras) != 0 || len(f.model.transfers.jobs) != 0 {
			t.Error("it tried")
		}
	})
}

func TestNoConnectionToTheSource(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one")
		f.goTo("one")
		f.disk("one").Add("/srv/a.txt", "x")
		f.takes("a.txt")
		f.goTo("")
		f.lose("one", errors.New("no route"))
		f.pastes("")
		f.says("Not copied", "There is no connection to one.")
	})
}

// What ends while the user looks at another machine does not reach the area there.
func TestSwitchingDuringATransfer(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, release := under(t, "one", "two")
		f.sees("Copy 0 %", true)
		f.goTo("two")
		f.sees("Copy 0 %", true)
		f.opened().take()
		release()
		f.settle()
		f.has("one", map[string]string{"/srv/a.txt": "from here"})
		f.has("two", map[string]string{"/srv/a.txt": ""})
		if got := f.areas[len(f.areas)-1].take(); len(got) != 0 {
			t.Errorf("the area of another machine got %q", got)
		}
		if f.model.hint.text != "Copied to one" {
			t.Errorf("hint %q", f.model.hint.text)
		}
		f.sees("Copy 0 %", false)
	})
}

func TestStoppingATransfer(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, release := under(t, "one")
		f.send(does((*Model).showTransfers))
		f.sees("Copy from this machine to one", true)
		f.send(keys("tab", "enter")...)
		f.settle()
		release()
		f.sees("Stopped after 0 of 1 entry", true)
		f.apart()
	})
}

func TestDetachingDuringATransfer(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, release := under(t, "one")
		defer release()
		f.send(does((*Model).detach))
		f.says("Detach?", "Files are still being copied, which stops.")
		f.presses("Cancel")
		if f.model.done || f.job().State.Over() {
			t.Fatal("it did not wait for the answer")
		}
		f.servers[""].HandOver() // never asks
		f.settle()
		if f.model.done || f.model.pop != nil {
			t.Fatal("another server ended the transfer")
		}
		f.send(does((*Model).detach))
		f.presses("Detach")
		if !f.model.done {
			t.Fatal("still attached")
		}
		release()
		f.model.transfers.all.Close() // as Run does
		f.apart()
	})
	inBubble(t, func(t *testing.T) {
		f, release := under(t, "one")
		defer release()
		f.send(quitMsg{})
		if !f.model.done {
			t.Error("a signal waits for an answer")
		}
	})
}

func TestSwitchingOffAMachineDuringATransfer(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, release := under(t, "one")
		defer release()
		f.goTo("")
		f.machinesPage()
		f.control("one", "● on")
		f.says(`Switch off "one"?`, "Files are still being copied")
		f.presses("Switch off")
		f.pass(2 * time.Second)
		if j := f.job(); j.State != transfer.Stopped {
			t.Errorf("%+v", j)
		}
		release()
		f.apart()
	})
}

func TestClosingTheLastSpaceDuringATransfer(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, release := under(t, "one")
		defer release()
		id := func() state.ID { sp, _ := f.model.client.Tab(); return sp.ID }
		f.send(does(func(m *Model) { m.askCloseSpace(id()) }))
		f.says("Close space?")
		if strings.Contains(strings.Join(f.dialog().lines, " "), "copied") {
			t.Error("the last space of another machine does not end the user interface")
		}
		f.presses("Cancel")
		f.goTo("")
		f.send(does(func(m *Model) { m.askCloseSpace(id()) }))
		f.says("Close space?", "Files are still being copied")
	})
}

func TestSendingToAnotherMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := newFleet(t, "one", "two", "three")
		f.lose("one", errors.New("no route"))
		f.servers["two"].SetDirs(folders("/home", "/", "me"))
		f.servers["three"].SetDirs(folders("/srv", "/", "app"))
		f.disk("").Add("/srv/a.txt", "a")
		f.opened()
		send := func() {
			f.host(func(h areaHost) {
				if !h.CanSend() {
					t.Error("nothing can be sent")
				}
				h.SendFiles([]api.FilesAt{{Root: "/srv", Path: "a.txt"}}, tea.PasteMsg{Content: "sent"})
			})
		}
		send()
		f.sees(`Send "a.txt"`, true)
		f.on("pickmachine")
		if got := f.labels(); !slices.Equal(got, []string{"two", "three"}) {
			t.Errorf("offers %q", got)
		}
		f.choose("three")
		f.snapshot("transfer_send")
		f.areas[0].take()
		f.on("picksend")
		f.settle()
		f.has("three", map[string]string{"/srv/a.txt": "a"})
		if got := f.areas[0].take(); !slices.Equal(got, []string{"paste sent"}) || f.model.hint.text != "Copied to three" {
			t.Errorf("the area got %q, hint %q", got, f.model.hint.text)
		}
		send()
		f.send(keys("tab")...)
		f.settle()
		f.send(keys("enter")...) // the first row sends too
		f.settle()
		f.says(`"a.txt" is there already`)

		f.send(keys("esc")...)
		f.pass(time.Second)
		f.goTo("two")
		f.host(func(h areaHost) {
			if h.CanSend() {
				t.Error("another machine offers to send")
			}
		})
		f.goTo("")
		f.lose("two", errors.New("no route"))
		f.lose("three", errors.New("no route"))
		send()
		if f.model.picker != nil || f.model.hint.text != "No other machine is connected" {
			t.Errorf("hint %q", f.model.hint.text)
		}
	})
}

func TestTransfersOnScreen(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := olderFleet(t, "one")
		release := f.busy()
		defer release()
		for _, name := range []string{"b.txt", "c.txt", "d.txt", "e.txt"} {
			f.disk("one").Add("/srv/"+name, "x")
			f.disk("one").Refuse("/srv/sub/"+name, "no permission")
		}
		f.disk("one").Add("/srv/sub", clienttest.Folder)
		f.takes("b.txt", "c.txt", "d.txt", "e.txt")
		f.pastes("sub")
		f.sees("2 copies 0 %", true)
		f.snapshot("transfers_status")
		f.send(does((*Model).showTransfers))
		f.snapshot("transfers_two")
		f.send(tea.WindowSizeMsg{Width: 40, Height: 24})
		f.snapshot("transfers_narrow")
		f.send(keys("esc")...)
		f.snapshot("transfers_narrow_button")
		f.send(does((*Model).showTransfers))
		window := f.model.pop.(*transferWindow)
		newest := window.job
		f.send(keys("down")...)
		if window.job == newest {
			t.Error("down does not go to the older one")
		}
		f.pass(time.Second)
		f.on("transfer:" + transferStop)
		release()
		f.settle()
		if a, b := f.model.transfers.jobs[0], f.model.transfers.jobs[1]; a.State != transfer.Stopped || b.Trouble != 4 {
			t.Errorf("%+v\n%+v", a, b)
		}
		f.send(tea.WindowSizeMsg{Width: 40, Height: 9})
		f.send(keys("up", "up", "pgdown", "pgdown", "pgdown", "pgdown")...)
		f.snapshot("transfers_low")
	})
}

// An older server has the client lead the copying.
func TestMoveToAnotherFileSystem(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := olderFleet(t, "one")
		f.goTo("one")
		disk := f.disk("one")
		disk.Add("/srv/a.txt", "a")
		disk.Add("/srv/b.txt", "b")
		disk.Add("/srv/mnt", clienttest.Folder)
		disk.Refuse("/srv/b.txt", "it changed after it was copied")
		area := f.opened()
		area.take()
		at := []api.FilesAt{{Root: "/srv", Path: "a.txt"}, {Root: "/srv", Path: "b.txt"}}
		f.host(func(h areaHost) { h.MoveFiles(at, api.FilesAt{Root: "/srv", Path: "mnt"}, false) })
		f.has("one", map[string]string{"/srv/mnt/a.txt": "a", "/srv/mnt/b.txt": "b", "/srv/a.txt": "", "/srv/b.txt": "b"})
		if f.model.hint.text != "Not all could be moved, see Transfers" {
			t.Errorf("hint %q", f.model.hint.text)
		}
		if got := area.take(); !slices.Equal(got, []string{"files arrived"}) {
			t.Errorf("the area got %q", got)
		}
		f.send(does((*Model).showTransfers))
		f.snapshot("transfers_move")
		disk.Refuse("/srv/b.txt", "")
		f.on("transfer:" + transferRetry)
		f.settle()
		if j := f.job(); j.State != transfer.Done || j.Trouble != 0 || disk.Has("/srv/b.txt") != "" {
			t.Errorf("%+v", j)
		}
	})
}

// A session on another machine that stands alone has only its own files.
func TestCopyingWithinOneMachine(t *testing.T) {
	f := startSide(t, wide, 24, &Sidebar{Narrow: func() int { return 0 }}, panes, proto.CapFilesCopy)
	f.model.side.Host = "example.com"
	f.host(func(h areaHost) {
		h.CopyFiles([]api.FilesAt{{Root: "/srv", Path: "a"}})
		if h.CanSend() {
			t.Error("there is no other machine")
		}
		h.PasteFiles(api.FilesAt{Root: "/srv"}, "")
	})
	if d, ok := f.model.pop.(*dialog); !ok || !strings.Contains(strings.Join(d.lines, ""), "cannot copy files") {
		t.Error("no way to connect is not said")
	}
	if f.model.transfers.copied.machine != machines.Own {
		t.Error("the entries are of another machine")
	}
}

func (f *fixture) host(do func(h areaHost)) {
	f.t.Helper()
	f.send(does(func(m *Model) { do(someArea(m)) }))
	f.settle()
}

func TestPercentAndSizes(t *testing.T) {
	for _, c := range []struct {
		job  transfer.Job
		want int
	}{
		{transfer.Job{}, 0},
		{transfer.Job{State: transfer.Copying, Bytes: 200, BytesDone: 199, Entries: 2, EntriesDone: 1}, 99},
		{transfer.Job{State: transfer.Copying, Bytes: 200, BytesDone: 200}, 99},
		{transfer.Job{State: transfer.Copying, Entries: 4, EntriesDone: 1}, 25},
		{transfer.Job{State: transfer.Done}, 100},
		{transfer.Job{State: transfer.Copying, Bytes: 1 << 60, BytesDone: 1 << 59}, 50},
	} {
		if got := transferPercent(c.job); got != c.want {
			t.Errorf("%+v: %d %%", c.job, got)
		}
	}
	for n, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1536: "1.5 KB", 3 << 20: "3.0 MB", 5 << 40: "5.0 TB"} {
		if got := sizeText(n); got != want {
			t.Errorf("%d: %q", n, got)
		}
	}
}
