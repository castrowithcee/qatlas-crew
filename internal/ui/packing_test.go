package ui

import (
	"path/filepath"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
)

// packer is a fleet that shows one, which packs, with the folder docs and the files a.txt and x.zip.
func packer(t *testing.T) (*fleet, *desk) {
	t.Helper()
	f, a := newFleet(t, "one"), &desk{t: t}
	f.model.side.Here = &Here{Dialog: a.dialog}
	d := f.disk("one")
	d.Jobs = &clienttest.Jobs{}
	d.Add("/srv/docs", clienttest.Folder)
	d.Add("/srv/a.txt", "a")
	f.goTo("one")
	return f, a
}

func paths(names ...string) (at []api.FilesAt) {
	for _, n := range names {
		at = append(at, api.FilesAt{Root: "/srv", Path: n})
	}
	return at
}

func TestPackAndUnpack(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := packer(t)
		f.opened().take()
		f.host(func(h areaHost) { h.PackFiles(paths("docs", "a.txt"), "both", api.ArchiveTarGz, nil) })
		if j := f.job(); j.State != transfer.Done || j.Made != "both.tar.gz" || f.model.hint.text != "Packed into both.tar.gz" {
			t.Errorf("hint %q, %+v", f.model.hint.text, j)
		}
		if got := f.areas[len(f.areas)-1].take(); !slices.Equal(got, []string{"files arrived"}) {
			t.Errorf("the area got %q", got)
		}
		f.host(func(h areaHost) { h.UnpackFiles(paths("x.zip")[0]) })
		if f.model.hint.text != "Unpacked into x" {
			t.Errorf("hint %q", f.model.hint.text)
		}
		want := []string{"pack docs,a.txt both tar.gz", "unpack x.zip"}
		if got := f.disk("one").Calls(); !slices.Equal(got, want) {
			t.Errorf("calls %q, want %q", got, want)
		}
		f.send(does((*Model).showTransfers))
		f.sees("Unpack on one", true)
		f.sees("Unpacked into x", true)
		f.apart()
	})
}

func TestStopPacking(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := packer(t)
		f.disk("one").SetBusy(true)
		f.host(func(h areaHost) { h.PackFiles(paths("docs"), "docs", api.ArchiveZip, nil) })
		f.sees("Pack 25 %", true)
		if len(f.model.transfers.copying()) != 0 {
			t.Error("packing would end with the client")
		}
		f.send(does((*Model).showTransfers))
		f.sees("Packing on one, 1 of 4 files", true)
		f.on("transfer:" + transferStop)
		f.settle()
		if j := f.job(); j.State != transfer.Stopped {
			t.Errorf("%+v", j)
		}
		f.sees("Stopped, no archive was made", true)
		if got := f.disk("one").Calls(); !slices.Contains(got, "end 1") {
			t.Errorf("calls %q", got)
		}
		f.apart()
	})
}

func TestPackingGoesOnAtTheMachine(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f, _ := packer(t)
		f.disk("one").SetBusy(true)
		f.host(func(h areaHost) { h.PackFiles(paths("docs"), "docs", api.ArchiveZip, nil) })
		f.model.transfers.all.Close()
		if got := f.disk("one").Calls(); slices.Contains(got, "end 1") {
			t.Errorf("calls %q", got)
		}
	})
}

func TestDownloadAsZip(t *testing.T) {
	home := homeWith(t, "Downloads/")
	into := filepath.Join(home, "Downloads")
	inBubble(t, func(t *testing.T) {
		f, a := packer(t)
		f.disk("one").Jobs.End = api.FileJob{Left: []api.FileLeft{{Name: "docs/pipe", Reason: "a special file"}}, LeftCount: 150}
		a.gives(into)
		f.host(func(h areaHost) { h.DownloadZip(paths("docs", "a.txt"), "srv", tea.PasteMsg{Content: "sent"}) })
		a.was("Download from one to this computer|folder")
		holds(t, filepath.Join(into, "srv.zip"), "docs,a.txt")
		if got := f.disk("one").Calls(); !slices.Equal(got, []string{"download docs,a.txt srv", "end 1"}) {
			t.Errorf("calls %q", got)
		}
		if got := f.disk("one").Has("/cache/0/srv.zip"); got != "" {
			t.Errorf("the archive is still there: %q", got)
		}
		if f.model.hint.text != "150 entries were left out, see Transfers" {
			t.Errorf("hint %q", f.model.hint.text)
		}
		f.send(does((*Model).showTransfers))
		f.sees("Downloaded, 150 entries were left out:", true)
		f.sees("docs/pipe: a special file", true)
		f.sees("and 149 more", true)
		f.apart()
	})
}

func TestPackingThatFails(t *testing.T) {
	for _, c := range []struct {
		name string
		jobs *clienttest.Jobs
		want string
	}{
		{"old server", nil, "qcrew on one needs a newer version to pack and unpack files"},
		{"unread", &clienttest.Jobs{End: api.FileJob{Failed: true, Reason: "something could not be read", UnreadCount: 1,
			Unread: []api.FileLeft{{Name: "docs/root", Reason: "permission denied"}}}}, "1 entry cannot be read"},
		{"full disk", &clienttest.Jobs{End: api.FileJob{Failed: true, Reason: "no space left"}}, "Not packed: one: no space left"},
	} {
		t.Run(c.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				f, _ := packer(t)
				f.disk("one").Jobs = c.jobs
				f.host(func(h areaHost) { h.PackFiles(paths("docs"), "docs", api.ArchiveZip, nil) })
				if j := f.job(); j.State != transfer.Failed {
					t.Errorf("%+v", j)
				}
				if c.jobs == nil {
					f.says(outdatedTitle, "Packing and unpacking files")
					f.presses("Close")
				}
				f.send(does((*Model).showTransfers))
				f.sees(c.want, true)
				f.apart()
			})
		})
	}
}
