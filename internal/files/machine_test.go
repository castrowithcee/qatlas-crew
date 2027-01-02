package files

import (
	"context"
	"slices"
	"strings"
	"testing"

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
		scan, err := NewScan(ScanQuery{Text: "note", Content: content})
		if err != nil {
			t.Fatal(err)
		}
		scan.Run(ctx, ScanTree{Files: pruned{FS: m, goos: "windows", root: "/"}, Root: "/", GOOS: "windows",
			Network: func(context.Context, string) []string { return []string{"Z:"} }})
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
