package files

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// descriptions are the actions with what is said about them.
func (f *fixture) descriptions() (out []string) {
	for _, a := range f.area.Actions() {
		out = append(out, a.Label+": "+a.Desc)
	}
	for _, e := range f.area.MenuEntries() {
		out = append(out, e.Label+": "+e.Desc)
	}
	return out
}

func TestUploadAndDownloadInFiles(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "new.txt"), []byte("from here"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := amongMachines(t, "one")
	var asked []string
	f.side.Here = &ui.Here{Dialog: func(_ context.Context, title string, folder bool, _ string) ([]string, error) {
		if asked = append(asked, title); folder {
			return []string{home}, nil
		}
		return []string{filepath.Join(home, "new.txt")}, nil
	}}
	f.disks["one"].Add("/srv/a.txt", "from there")
	f.gone("Upload", "Download")

	f.goTo("one")
	f.gone("Send to")
	f.click("docs/")
	for _, want := range []string{"Upload: From this computer", "Upload folder: From this computer", "Download: To this computer"} {
		if got := f.descriptions(); !slices.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
	f.click("Upload")
	f.arrives("one", "/srv/docs/new.txt", "from here") // into the marked folder
	f.click("a.txt")
	f.press(tea.Key{Code: 'm', Text: "m"})
	f.see("Upload here", "Upload folder here", "Download")
	f.choose("Upload here")
	f.arrives("one", "/srv/new.txt", "from here")
	f.until("the list to show it", func() bool { return f.shows("new.txt") })

	f.ctrlClick("a.txt")
	f.ctrlClick("docs/")
	f.see("2 selected", "Upload", "Download")
	f.click("Download")
	f.until("the files here", func() bool {
		a, _ := os.ReadFile(filepath.Join(home, "a.txt"))
		old, _ := os.ReadFile(filepath.Join(home, "docs", "old.txt"))
		return string(a) == "from there" && string(old) == "old"
	})
	f.gone("2 selected")
	want := []string{"Upload from this computer to one", "Upload from this computer to one", "Download from one to this computer"}
	if !slices.Equal(asked, want) {
		t.Errorf("asked %q", asked)
	}
}

// The session of --remote has no server here, and the machine it runs on may have no desktop.
func TestUploadAndDownloadOfRemote(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := os.WriteFile(filepath.Join(home, "new.txt"), []byte("from web-1"), 0o600); err != nil {
		t.Fatal(err)
	}
	disk := clienttest.NewFiles("/work/demo", map[string]string{"/work/demo/a.txt": "from there"})
	f := opened(t, 110, 30, demo())
	disk.Serve(f.server)
	f.side.Host = "example.com"
	f.side.Here = &ui.Here{Name: "web-1"}
	f.side.Extra = func(context.Context) (*proto.Conn, error) {
		s, conn := clienttest.Start(t, nil)
		disk.Serve(s)
		return conn, nil
	}
	f.refresh()
	until := func(what string, cond func() bool) {
		t.Helper()
		testutil.WaitFor(t, deadline, what, func() bool {
			f.model.Update(ui.TransferWake())
			return cond()
		})
	}
	f.click("a.txt")
	f.click("Upload")
	f.see("Upload from web-1 to example.com", "Into /work/demo on example.com.", "Crew runs on web-1")
	f.click("new.txt")
	f.click("Upload 1")
	until("the upload", func() bool { return disk.Has("/work/demo/new.txt") == "from web-1" })
	f.gone("Upload folder")
	f.click("Download")
	f.see("Download from example.com to web-1")
	f.click("Download here")
	until("the download", func() bool {
		got, _ := os.ReadFile(filepath.Join(home, "a.txt"))
		return string(got) == "from there"
	})

	// A dropped file is one of this machine too, not of the target.
	dropped := filepath.Join(home, "dropped.txt")
	if err := os.WriteFile(dropped, []byte("from the desktop"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.send(tea.PasteMsg{Content: dropped})
	f.see(`Copy "dropped.txt"?`, "Into /work/demo on example.com.")
	f.press(enter)
	until("the dropped file", func() bool { return disk.Has("/work/demo/dropped.txt") == "from the desktop" })
}

func TestNoDownloadOfNothing(t *testing.T) {
	f := amongMachines(t, "one")
	f.side.Here = &ui.Here{Dialog: func(context.Context, string, bool, string) ([]string, error) {
		return nil, errors.New("no program")
	}}
	f.disks["one"].Add("/srv/empty", clienttest.Folder)
	f.goTo("one")
	f.open("empty/")
	f.press(down) // the row that says that it is empty
	if all := strings.Join(f.descriptions(), "\n"); strings.Contains(all, "Download") || !strings.Contains(all, "Upload") {
		t.Errorf("without a marked entry\n%s", all)
	}
	f.click("Upload")
	f.see("Upload from this computer to one", "Into /srv/empty on one.")
}

// Upload and Download have no key, which must not keep the list of actions from opening.
func TestActionsWithoutAKeyAreInTheList(t *testing.T) {
	home := t.TempDir()
	f := amongMachines(t, "one")
	var asked []bool
	f.side.Here = &ui.Here{Dialog: func(_ context.Context, _ string, folder bool, _ string) ([]string, error) {
		asked = append(asked, folder)
		return []string{home}, nil
	}}
	f.click("docs/")
	f.press(tea.Key{Code: tea.KeySpace, Mod: tea.ModCtrl})
	f.see("Send to")
	f.press(esc)
	f.goTo("one")
	f.click("docs/")
	f.press(tea.Key{Code: tea.KeySpace, Mod: tea.ModCtrl})
	f.see("Upload", "Download")
	for _, r := range "download" {
		f.press(tea.Key{Code: r, Text: string(r)})
	}
	f.press(enter)
	f.until("the file dialog", func() bool { return len(asked) == 1 })
}
