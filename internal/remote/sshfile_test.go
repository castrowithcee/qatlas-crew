package remote

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/store"
)

func TestDirectoryWithSSHConfig(t *testing.T) {
	l := store.Layout{Root: t.TempDir()}
	file := filepath.Join(t.TempDir(), "my ssh", "config")
	format := func() string {
		t.Helper()
		data, err := os.ReadFile(directoryFile(l))
		if err != nil {
			t.Fatal(err)
		}
		return string(data[:len(`{"format":1`)])
	}
	if _, err := Add(l, "usual", "build", ""); err != nil || format() != `{"format":1` {
		t.Fatal(format(), err)
	}
	if _, err := Add(l, "own", "build", "", file); err != nil || format() != `{"format":2` {
		t.Fatal(format(), err)
	}
	all, err := Machines(l)
	if err != nil || len(all) != 2 || all[0].SSHConfig != "" || all[1].SSHConfig != file {
		t.Fatal(all, err)
	}
	// What an older version does with it.
	var unknown *store.FormatError
	if err := store.ReadState(directoryFile(l), directoryFormat, new(directory)); !errors.As(err, &unknown) {
		t.Fatal(err)
	}
	if _, err := Remove(l, "own"); err != nil || format() != `{"format":1` {
		t.Fatal(format(), err)
	}
	for _, bad := range []string{"relative", file + "\n", file + strings.Repeat("x", maxConfigPath)} {
		if _, err := Add(l, "bad", "build", "", bad); err == nil {
			t.Errorf("path %q was taken", bad)
		}
	}
}

func TestArgumentsWithSSHConfig(t *testing.T) {
	file := filepath.Join(t.TempDir(), "my config")
	usual := SSH{Target: "build", Layout: store.Layout{Root: "r"}, Managed: true}
	own := usual
	own.Config = file
	if got := own.arguments(false, "x"); !slices.Equal(got[:2], []string{"-F", file}) {
		t.Error(got)
	}
	if got := usual.arguments(false, "x"); slices.Contains(got, "-F") {
		t.Error(got)
	}
	if usual.identity() != "build" || own.identity() == usual.identity() || own.windowsNote() == usual.windowsNote() {
		t.Error("the file does not tell them apart")
	}
	if _, err := own.program(); err == nil || !strings.Contains(err.Error(), "cannot read") {
		t.Error(err)
	}
	err := &Error{Target: "build", Config: file, Kind: ErrHostKeyUnknown}
	if !strings.Contains(err.Error(), "'ssh -F "+PathWord(file)+" -- build'") {
		t.Error(err)
	}
}
