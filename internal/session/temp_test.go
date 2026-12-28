package session

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/store"
)

func TestPaneTempIsNotInherited(t *testing.T) {
	root := t.TempDir()
	tmp := filepath.Join(root, "tmp")
	own := filepath.Join(tmp, "folder")
	if err := os.MkdirAll(own, 0o700); err != nil {
		t.Fatal(err)
	}
	foreign := t.TempDir()
	inside := []string{own, filepath.Join(tmp, "gone"), tmp}
	linked := filepath.Join(foreign, "link")
	if err := os.Symlink(root, linked); err == nil {
		inside = append(inside, filepath.Join(linked, "tmp", "gone"))
	}
	for _, value := range inside {
		env := withoutPaneTemp([]string{"TMPDIR=" + value, "CLAUDE_CODE_TMPDIR=" + value, "KEPT=" + value}, tmp)
		if !slices.Equal(env, []string{"KEPT=" + value}) {
			t.Errorf("%s: %q", value, env)
		}
	}
	for _, value := range []string{foreign, root, tmp + "-beside", "relative", ""} {
		env := []string{"TMPDIR=" + value, "TEMP=" + value, "TMP=" + value}
		if got := withoutPaneTemp(env, tmp); !slices.Equal(got, env) {
			t.Errorf("%q: %q", value, got)
		}
	}
	got := withoutPaneTemp([]string{"TEMP=" + own}, tmp)
	if runtime.GOOS == "windows" {
		if len(got) != 1 || !strings.HasPrefix(got[0], "TEMP=") || strings.Contains(got[0], own) {
			t.Errorf("no temporary folder again: %q", got)
		}
	} else if len(got) != 0 {
		t.Errorf("kept %q", got)
	}
}

// The server and the holder are started with this description.
func TestServerDoesNotInheritPaneTemp(t *testing.T) {
	l := store.Layout{Root: t.TempDir()}
	if err := l.Ensure(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(l, "work")
	if err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(l.Tmp(), "gone")
	for _, name := range paneTemp {
		t.Setenv(name, inside)
	}
	for _, role := range []string{ServerCommand, HolderCommand} {
		c, err := s.command(role)
		if err != nil {
			t.Fatal(err)
		}
		_ = c.log.Close()
		for _, kv := range c.env {
			if strings.HasSuffix(kv, "="+inside) {
				t.Errorf("%s: %s", role, kv)
			}
		}
	}
}

func TestDeleteRemovesTheTempFoldersOfTheSession(t *testing.T) {
	l := store.Layout{Root: t.TempDir()}
	var dirs []string
	var first *Session
	for _, name := range []string{"delete-temp-one", "delete-temp-two"} {
		s, err := Open(l, name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(s.StateDir(), 0o700); err != nil {
			t.Fatal(err)
		}
		dir, err := store.Temp{Dir: l.Tmp(), Session: name}.Create("pn_1", 4096)
		if err != nil {
			t.Fatal(err)
		}
		dirs = append(dirs, dir)
		if first == nil {
			first = s
		}
	}
	if err := first.Delete(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(dirs[0]); !os.IsNotExist(err) {
		t.Errorf("the folder stays: %v", err)
	}
	if _, err := os.Stat(dirs[1]); err != nil {
		t.Errorf("the folder of the other session: %v", err)
	}
}
