package transfer

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func makeFiles(t *testing.T, all map[string]string) {
	t.Helper()
	for name, content := range all {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func here(root, path string) Place {
	return Place{Machine: root, Name: "this computer", At: api.FilesAt{Root: root, Path: path},
		Open: func(context.Context) (Side, error) { return Local(), nil }}
}

// finish waits for the end of a job.
func finish(t *testing.T, m *Manager, id int) (out Job) {
	t.Helper()
	testutil.WaitFor(t, 30*time.Second, "the end of the job", func() bool {
		for _, j := range m.Jobs() {
			if out = j; j.ID == id && j.State == Asking {
				m.Answer(id, KeepBoth)
			} else if j.ID == id {
				return j.State.Over()
			}
		}
		return false
	})
	return out
}

func TestLocalFiles(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	large := string(make([]byte, 100)) + string(make([]byte, 3*api.MaxTransferPart)) + "end"
	makeFiles(t, map[string]string{
		filepath.Join(from, "a, b.txt"):          "one",
		filepath.Join(from, "docs", "deep", "c"): "two",
		filepath.Join(from, "large"):             large,
		filepath.Join(to, "in", "a, b.txt"):      "old",
	})
	m := New()
	defer m.Close()
	job := finish(t, m, m.Start(Order{From: here(from, ""), To: here(to, "in"), Paths: []string{"a, b.txt", "docs", "large"}}))
	if job.State != Done || job.Trouble != 0 || job.Err != nil {
		t.Fatalf("%+v", job)
	}
	if want := []string{"a, b 2.txt", "docs", "large"}; !reflect.DeepEqual(job.Names, want) {
		t.Errorf("the names are %q, want %q", job.Names, want)
	}
	for name, want := range map[string]string{"a, b.txt": "old", "docs/deep/c": "two", "large": large, job.Names[0]: "one"} {
		if got, err := os.ReadFile(filepath.Join(to, "in", name)); err != nil || string(got) != want {
			t.Errorf("%s has %d bytes, want %d: %v", name, len(got), len(want), err)
		}
	}

	job = finish(t, m, m.Start(Order{From: here(filepath.Join(from, "none"), ""), To: here(to, ""), Paths: []string{"x"}}))
	if job.State != Failed || job.Err == nil {
		t.Errorf("a folder that is not there: %+v", job)
	}
	if _, err := Local().Check(t.Context(), api.TransferCheck{FilesAt: api.FilesAt{Root: "in"}}); err == nil {
		t.Error("a relative root is taken")
	}
}

func TestChoose(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	at := func(parts ...string) string { return filepath.Join(append([]string{root}, parts...)...) }
	makeFiles(t, map[string]string{at("a", "x"): "", at("b", "deep", "y"): "", at("b", "z"): ""})
	drive := filepath.VolumeName(root) + string(filepath.Separator)
	for _, c := range []struct {
		name  string
		paths []string
		want  []Chosen
		unfit int
	}{
		{"nothing", nil, nil, 0},
		{"one folder", []string{at("a", "x"), at("a", "none")}, []Chosen{{at("a"), []string{"x", "none"}}}, 0},
		{"several", []string{at("a", "x"), at("b", "deep", "y"), at("b", "z")}, []Chosen{{root, []string{"a/x", "b/deep/y", "b/z"}}}, 0},
		{"a folder and what is in it", []string{at("b", "deep"), at("b", "deep", "y")}, []Chosen{{at("b"), []string{"deep", "deep/y"}}}, 0},
		{"no entries", []string{drive, "relative", at("a", "\xff"), at("a", "x")}, []Chosen{{at("a"), []string{"x"}}}, 3},
	} {
		if got, unfit := Choose(c.paths); !reflect.DeepEqual(got, c.want) || unfit != c.unfit {
			t.Errorf("%s: %q, %d left out", c.name, got, unfit)
		}
	}
	if runtime.GOOS == "windows" {
		if got, _ := Choose([]string{`C:\a\x`, `D:\b\y`, `c:\z`}); len(got) != 2 || len(got[0].Paths) != 2 {
			t.Errorf("two drives: %q", got)
		}
		return
	}
	if err := os.Symlink(at("b", "deep"), at("a", "link")); err != nil { // an absolute one leads out of any root
		t.Fatal(err)
	}
	if got, _ := Choose([]string{at("a", "x"), at("a", "link", "y")}); !reflect.DeepEqual(got, []Chosen{{root, []string{"a/x", "b/deep/y"}}}) {
		t.Errorf("a link on the way: %q", got)
	}
}
