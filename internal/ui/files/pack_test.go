package files

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

// packing lets the files pack: the connection for it records what is asked and adds what was made to the list.
func (f *fixture) packing(t *testing.T) *[]api.FilesPack {
	t.Helper()
	var asked []api.FilesPack
	f.side.Extra = func(context.Context) (*proto.Conn, error) {
		s, conn := clienttest.Start(t, nil)
		s.Answer(api.MethodFilesPack, func(raw json.RawMessage) (any, string) {
			p := decode[api.FilesPack](raw)
			asked = append(asked, p)
			f.disk.set(func() {
				top := key(f.disk.root, "")
				f.disk.folders[top] = append(f.disk.folders[top], file(p.Name+"."+p.Format))
			})
			return api.FileJobStarted{Job: "1"}, ""
		})
		s.Answer(api.MethodFilesJobRead, func(json.RawMessage) (any, string) {
			p := asked[len(asked)-1]
			return api.FileJob{Done: true, Root: f.disk.root, Path: p.Name + "." + p.Format}, ""
		})
		return conn, nil
	}
	return &asked
}

func TestPackFromTheMenu(t *testing.T) {
	f := opened(t, 90, 30, demo())
	asked := f.packing(t)
	f.rightClick("main.go")
	f.see("Pack")
	f.gone("Unpack", "Download as ZIP") // it is no archive, and the files are on this machine
	f.click("Pack")
	f.see(`Pack "main.go"`, "Format", "● .zip", "○ .tar.gz")
	f.snapshot("pack_ask")
	f.click("○ .tar.gz")
	f.see("● .tar.gz")
	f.press(enter)
	testutil.WaitFor(t, deadline, "the archive", func() bool {
		f.send(ui.TransferWake())
		f.settle()
		f.refresh()
		return f.area.at.markedPath() == "main.tar.gz"
	})
	if len(*asked) != 1 || (*asked)[0].Name != "main" || !slices.Equal((*asked)[0].Names, []string{"main.go"}) {
		t.Errorf("asked %+v", *asked)
	}
	f.rightClick("main.tar.gz")
	f.see("Unpack")
}

func TestPackASelectionOfOneFolderOnly(t *testing.T) {
	f := opened(t, 90, 30, demo())
	f.click("Select")
	space, down := tea.Key{Code: tea.KeySpace, Text: " "}, tea.Key{Code: tea.KeyDown}
	f.press(space, down, space, down, space)
	f.see("Pack")
	f.click("Pack")
	f.see("Pack 2 entries", "demo")
}
