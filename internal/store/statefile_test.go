package store

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

type sample struct {
	Name string `json:"name"`
}

func TestStateRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s.json")
	if err := WriteState(p, 1, sample{"a"}); err != nil {
		t.Fatal(err)
	}
	var got sample
	if err := ReadState(p, 1, &got); err != nil || got.Name != "a" {
		t.Fatalf("ReadState = %v, %+v", err, got)
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(p); info.Mode().Perm() != 0o600 {
			t.Errorf("mode %o, want 600", info.Mode().Perm())
		}
	}
}

func TestReadMissing(t *testing.T) {
	err := ReadState(filepath.Join(t.TempDir(), "none.json"), 1, &sample{})
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("err = %v, want not exist", err)
	}
}

func TestUnknownFormatIsRejectedAndKept(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s.json")
	orig := []byte(`{"format":7,"data":{"name":"future"}}`)
	if err := os.WriteFile(p, orig, 0o600); err != nil {
		t.Fatal(err)
	}
	var fe *FormatError
	if err := ReadState(p, 1, &sample{}); !errors.As(err, &fe) || fe.Got != 7 {
		t.Fatalf("ReadState err = %v", err)
	}
	if err := WriteState(p, 1, sample{"new"}); !errors.As(err, &fe) {
		t.Fatalf("WriteState err = %v", err)
	}
	if got, _ := os.ReadFile(p); string(got) != string(orig) {
		t.Fatalf("file changed: %s", got)
	}
}

func TestBrokenFileIsReported(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s.json")
	os.WriteFile(p, []byte(`{"format":1,"data":`), 0o600)
	if err := ReadState(p, 1, &sample{}); err == nil {
		t.Fatal("expected an error")
	}
}

func TestFailedWriteKeepsOldFileAndLeavesNoTemp(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "s.json")
	if err := WriteState(p, 1, sample{"old"}); err != nil {
		t.Fatal(err)
	}
	renameFile = func(string, string) error { return errors.New("crash before swap") }
	t.Cleanup(func() { renameFile = os.Rename })
	if err := WriteState(p, 1, sample{"new"}); err == nil {
		t.Fatal("expected an error")
	}
	var got sample
	if err := ReadState(p, 1, &got); err != nil || got.Name != "old" {
		t.Fatalf("old file lost: %v %+v", err, got)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("temp file left behind: %v", entries)
	}
}

func TestWriteIntoMissingFolderFails(t *testing.T) {
	if err := WriteState(filepath.Join(t.TempDir(), "no", "s.json"), 1, sample{}); err == nil {
		t.Fatal("expected an error")
	}
}
