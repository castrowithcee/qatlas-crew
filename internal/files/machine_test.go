package files

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
)

func TestSystemFolders(t *testing.T) {
	for _, tc := range []struct {
		goos, rel string
		want      bool
	}{
		{"linux", "proc", true},
		{"linux", "sys", true},
		{"linux", "dev", true},
		{"linux", "run/user", true},
		{"linux", "run/media", false},
		{"linux", "run", false},
		{"linux", "home/proc", false},
		{"darwin", "System/Volumes", true},
		{"darwin", "dev", true},
		{"darwin", "System", false},
		{"windows", "proc", false},
		{"windows", "C:/run/x", false},
	} {
		if got := leftOut(tc.goos, tc.rel); got != tc.want {
			t.Errorf("%s %s: %v", tc.goos, tc.rel, got)
		}
	}
}

// The drives of Windows are the folders of "/". One in the network is not entered, and hits lie below their drive.
func TestScanOfWindowsDrives(t *testing.T) {
	ctx := context.Background()
	m := memfs.New()
	for _, dir := range []string{"/C:", "/D:", "/Z:"} {
		if err := m.Mkdir(ctx, dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := m.Create(ctx, dir+"/note", 0o644, strings.NewReader("note\n")); err != nil {
			t.Fatal(err)
		}
	}
	for _, content := range []bool{false, true} {
		var open atomic.Int32
		scan, err := NewScan(ScanQuery{Text: "note", Content: content})
		if err != nil {
			t.Fatal(err)
		}
		all := &drives{names: m.List, opened: map[string]*drive{}, open: func(_ context.Context, name string) (fsys.FS, func() error, error) {
			if name == "Z:" {
				t.Error("opened the drive in the network")
			}
			open.Add(1)
			return m, func() error { open.Add(-1); return nil }, nil
		}}
		scan.Run(ctx, ScanTree{Files: pruned{FS: all, goos: "windows", root: "/"}, Root: "/", GOOS: "windows",
			Network: func(context.Context, string) []string { return []string{"Z:"} }})
		if open.Load() < 2 || all.close() != nil || open.Load() != 0 {
			t.Errorf("content %v: %d drives open", content, open.Load())
		}
		got := scan.Since(0)
		var hits []string
		for _, h := range got.Hits {
			hits = append(hits, h.Root+"|"+h.Path)
		}
		slices.Sort(hits)
		if !slices.Equal(hits, []string{`C:\|note`, `D:\|note`}) || !slices.Equal(got.Network, []string{`Z:\`}) {
			t.Errorf("content %v: %v %+v", content, hits, got)
		}
	}
}

func TestSameBytes(t *testing.T) {
	if got := sameBytes("a\xffä\xc3"); got != "a?ä?" {
		t.Errorf("%q", got)
	}
}

// Nothing leads out of the folder that stands for the machine, and a drive in the network is not asked about.
func TestMachineStaysBelowItsRoot(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note"), []byte("note"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := fsys.AbsPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	at, err := MachineTree(ctx, "linux", root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = at.Close() }()
	bound := at.Files.(pruned).FS.(*Access)
	if _, err := at.Files.Open(ctx, path.Join(path.Dir(bound.root), "other")); !errors.Is(err, fsys.ErrInvalid) {
		t.Errorf("outside: %v", err)
	}
	all, err := fsys.Entries(fsys.NameOnly(ctx, path.Join(bound.root, "note")), at.Files, bound.root)
	if err != nil || !all["note"].NameOnly {
		t.Errorf("%+v, %v", all, err)
	}
}
