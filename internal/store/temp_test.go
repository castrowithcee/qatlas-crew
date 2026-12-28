package store

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func temp(t *testing.T, session string) Temp {
	t.Helper()
	return Temp{Dir: Layout{Root: t.TempDir()}.Tmp(), Session: session}
}

func create(t *testing.T, of Temp, pane string) string {
	t.Helper()
	dir, err := of.Create(pane, 4096)
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// link makes a link, which Windows may not allow.
func link(t *testing.T, target, name string) {
	t.Helper()
	if err := os.Symlink(target, name); err != nil {
		t.Skip("no symbolic links:", err)
	}
}

func precious(t *testing.T) (dir, file string) {
	t.Helper()
	dir = t.TempDir()
	file = filepath.Join(dir, "precious")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, file
}

func TestTempFolders(t *testing.T) {
	one := temp(t, "one")
	two := Temp{Dir: one.Dir, Session: "two"}
	mine, other := create(t, one, "pn_1"), create(t, two, "pn_1")
	if mine == other || create(t, one, "pn_1") != mine {
		t.Fatalf("folders %s and %s", mine, other)
	}
	if info, err := os.Stat(mine); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o700 {
		t.Errorf("folder %v, %v", info, err)
	}
	unknown := filepath.Join(one.Dir, "unknown")
	if err := os.WriteFile(unknown, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := one.Panes(); !slices.Equal(got, []string{"pn_1"}) {
		t.Errorf("panes %v", got)
	}
	refusesOtherNames(t, one)
	outside, file := precious(t)
	if err := os.WriteFile(filepath.Join(mine, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	link(t, outside, filepath.Join(mine, "out"))
	if err := one.Remove("pn_1"); err != nil {
		t.Fatal(err)
	}
	if exists(mine) || !exists(other) || !exists(unknown) || !exists(file) {
		t.Errorf("left: mine %v, other %v, unknown %v, target %v", exists(mine), exists(other), exists(unknown), exists(file))
	}
}

func refusesOtherNames(t *testing.T, of Temp) {
	t.Helper()
	for _, pane := range []string{"", ".", "..", "pn_1/..", "x"} {
		if of.Remove(pane) == nil {
			t.Errorf("removed %q", pane)
		}
	}
}

func TestTempNeverThroughALink(t *testing.T) {
	outside, file := precious(t)
	one := temp(t, "one")
	create(t, one, "pn_2")
	link(t, outside, one.Path("pn_1"))
	if _, err := one.Create("pn_1", 4096); err == nil || one.Usable("pn_1") != "" {
		t.Error("a link was taken as the folder")
	}
	if one.Remove("pn_1") == nil || !exists(file) || !exists(one.Path("pn_1")) || slices.Contains(one.Panes(), "pn_1") {
		t.Error("the link was not left alone")
	}

	linked := temp(t, "one")
	behind := filepath.Join(outside, linked.prefix()+"pn_1")
	if err := os.Mkdir(behind, 0o700); err != nil {
		t.Fatal(err)
	}
	link(t, outside, linked.Dir)
	if _, err := linked.Create("pn_3", 4096); err == nil {
		t.Error("created behind a link")
	}
	if len(linked.Panes()) != 0 || linked.Remove("pn_1") == nil || !exists(behind) || !exists(file) {
		t.Error("tmp behind a link was touched")
	}
}

func TestTempTakesNothingForeignAndNoLongPath(t *testing.T) {
	one := temp(t, "one")
	create(t, one, "pn_2")
	if err := os.WriteFile(one.Path("pn_1"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := one.Create("pn_1", 4096); err == nil {
		t.Error("a file was taken as the folder")
	}
	long := Temp{Dir: filepath.Join(t.TempDir(), strings.Repeat("x", TempPathMax), "tmp"), Session: "one"}
	if _, err := long.Create("pn_1", TempPathMax); err == nil || exists(long.Dir) {
		t.Error("a long path was taken")
	}
}
