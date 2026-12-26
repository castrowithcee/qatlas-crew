package transfer

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// refusing is this machine, except that it does not take the file refused.
type refusing struct {
	Side
	refused *string
}

func (r refusing) Put(ctx context.Context, p api.TransferPut) (api.TransferOutcomes, error) {
	if i := slices.IndexFunc(p.Entries, func(e api.TransferNew) bool { return e.Path == *r.refused }); i >= 0 {
		p.Entries = slices.Clone(p.Entries)
		p.Entries[i].Kind = api.FileKindOther
	}
	return r.Side.Put(ctx, p)
}

func lockFolders(root string, mode fs.FileMode) {
	for _, name := range []string{"d/sub", "d"} {
		_ = os.Chmod(filepath.Join(root, name), mode)
	}
}

func TestCopiesStayReadOnly(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	texts := map[string]string{"d/small": "s", "d/large": strings.Repeat("0123456789abcdef", 1<<16), "d/sub/run": "r"}
	for name, text := range texts {
		p := filepath.Join(from, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte(text), 0o644), os.Chmod(p, 0o444)); err != nil {
			t.Fatal(err)
		}
	}
	lockFolders(from, 0o555)
	t.Cleanup(func() { lockFolders(from, 0o755); lockFolders(to, 0o755) }) // or nobody could remove them
	refused := "d/sub/run"
	place := func(name, dir string, side Side) Place {
		return Place{Machine: name, Name: name, At: api.FilesAt{Root: dir}, Open: func(context.Context) (Side, error) { return side, nil }}
	}
	m := New()
	defer m.Close()
	id := m.Start(Order{From: place("a", from, Local()), To: place("b", to, refusing{Local(), &refused}), Paths: []string{"d"}})
	ended := func(trouble int) {
		t.Helper()
		testutil.WaitFor(t, 20*time.Second, "the copy to end", func() bool { return m.Jobs()[0].State.Over() })
		if j := m.Jobs()[0]; j.State != Done || j.Trouble != trouble {
			t.Fatalf("%+v", j)
		}
	}
	mode := func(name string) fs.FileMode {
		t.Helper()
		info, err := os.Stat(filepath.Join(to, name))
		if err != nil {
			t.Fatal(err)
		}
		return info.Mode().Perm()
	}
	ended(1)
	if got := mode("d/sub"); got&0o200 == 0 {
		t.Errorf("a folder that lacks a file has %v", got)
	}
	refused = ""
	m.Retry(id)
	ended(0)
	for name, text := range texts {
		if b, err := os.ReadFile(filepath.Join(to, name)); err != nil || string(b) != text {
			t.Errorf("%s: %d bytes, %v", name, len(b), err)
		}
		if got := mode(name); got != 0o444 {
			t.Errorf("%s has %v", name, got)
		}
	}
	if runtime.GOOS == "windows" { // where the mark says nothing about a folder
		return
	}
	for _, name := range []string{"d", "d/sub"} {
		if got := mode(name); got != 0o555 {
			t.Errorf("%s has %v", name, got)
		}
	}
}

// losing is a machine whose first answer is lost.
type losing struct {
	*fakeSide
	lost bool
}

func (l *losing) Put(ctx context.Context, p api.TransferPut) (api.TransferOutcomes, error) {
	out, err := l.fakeSide.Put(ctx, p)
	if !l.lost {
		l.lost = true
		return api.TransferOutcomes{}, errors.New("the line is gone")
	}
	return out, err
}

func TestFolderWithALostAnswerGetsItsRights(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		from := &fakeSide{list: func(api.TransferList) (api.TransferListed, error) {
			return api.TransferListed{Root: "/", Entries: []api.TransferEntry{{Kind: api.FileKindDir, Modified: 5, Mode: 0o555}}}, nil
		}}
		to := &losing{fakeSide: &fakeSide{}}
		o := order(from, to.fakeSide, "d")
		o.To.Open = func(context.Context) (Side, error) { return to, nil }
		m := New()
		defer m.Close()
		id := m.Start(o)
		only(t, m, Failed)
		m.Retry(id)
		only(t, m, Done)
		if last := to.news[len(to.news)-1]; !last.Stamp || last.Mode != 0o555 || last.Modified != 5 {
			t.Errorf("%+v", to.news)
		}
	})
}
