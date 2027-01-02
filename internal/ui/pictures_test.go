package ui

import (
	"context"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func TestAnOwnReaderReadsFromTheMachineOfTheArea(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		f := inWindow(t)
		f.disk("one").Add("/srv/shot.png", "pixels of one")
		f.disk("").Add("/srv/shot.png", "pixels of here")
		var got string
		f.send(does(func(m *Model) {
			open, ok := (areaHost{m, m.files.front()}).OwnReader()
			if !ok {
				t.Fatal("no reader")
			}
			side, err := open(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = side.Close() }()
			out, err := side.Read(context.Background(), api.TransferRead{FilesAt: api.FilesAt{Root: "/srv"},
				Parts: []api.TransferWanted{{Path: "shot.png", Size: 100}}})
			if err != nil || len(out.Parts) != 1 {
				t.Fatalf("%v %v", out, err)
			}
			got = string(out.Parts[0].Data)
		}))
		f.settle()
		if got != "pixels of one" {
			t.Errorf("read %q", got)
		}
	})
}
