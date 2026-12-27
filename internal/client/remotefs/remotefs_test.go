package remotefs

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
)

// liar is a server whose answers make no sense. Reading real servers is tested in internal/cli.
type liar struct {
	transfer.Side // nil: nothing else is asked of it
	kind          string
	entries       []api.TransferEntry
	parts         []api.TransferData
}

func (l liar) Check(context.Context, api.TransferCheck) (api.TransferNames, error) {
	return api.TransferNames{Names: []api.TransferName{{Kind: l.kind}}}, nil
}

func (l liar) List(context.Context, api.TransferList) (api.TransferListed, error) {
	return api.TransferListed{Entries: l.entries}, nil
}

func (l liar) Read(context.Context, api.TransferRead) (api.TransferContents, error) {
	return api.TransferContents{Parts: l.parts}, nil
}

func (liar) Close() error { return nil }

func TestAnswersThatMakeNoSense(t *testing.T) {
	file := api.TransferEntry{Kind: api.FileKindFile, Size: 4, Revision: "r"}
	negative, other := file, file
	negative.Size, other.Index = -1, 1
	done := func(data string) []api.TransferData {
		return []api.TransferData{{Status: api.TransferDone, Data: []byte(data)}}
	}
	for name, l := range map[string]liar{
		"no entry":        {kind: api.FileKindFile},
		"another entry":   {kind: api.FileKindFile, entries: []api.TransferEntry{other}},
		"negative size":   {kind: api.FileKindFile, entries: []api.TransferEntry{negative}},
		"no part":         {kind: api.FileKindFile, entries: []api.TransferEntry{file}},
		"too much data":   {kind: api.FileKindFile, entries: []api.TransferEntry{file}, parts: done("12345")},
		"too little data": {kind: api.FileKindFile, entries: []api.TransferEntry{file}, parts: done("")},
	} {
		f := New("/shown", func(context.Context) (transfer.Side, error) { return l, nil })
		defer f.Close()
		opened, err := f.Open("a")
		if err == nil {
			_, err = io.ReadAll(opened)
		}
		if !errors.Is(err, errAnswer) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAbsoluteTargetsOfWindows(t *testing.T) {
	for _, target := range []string{"/etc/passwd", "C:/x", "c:x", `\\host\share`} {
		l := liar{entries: []api.TransferEntry{{Kind: api.FileKindLink, Target: target}}}
		f := New(`C:\shown`, func(context.Context) (transfer.Side, error) { return l, nil })
		defer f.Close()
		if got, err := f.target(context.Background(), "a"); err == nil {
			t.Errorf("%s leads to %q", target, got)
		}
	}
}
