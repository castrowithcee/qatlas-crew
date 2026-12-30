package transfer

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func TestCopyOutOfAnArchive(t *testing.T) {
	big := bytes.Repeat([]byte("0123456789"), 100_000) // travels in parts
	var packed bytes.Buffer
	w := zip.NewWriter(&packed)
	f, err := w.Create("d/big")
	if err == nil {
		_, err = f.Write(big)
	}
	if err != nil || w.Close() != nil {
		t.Fatal(err)
	}
	from, to := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(from, "a.zip"), packed.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	place := func(machine, root string) Place {
		return Place{Machine: machine, Name: machine, At: api.FilesAt{Root: root},
			Open: func(context.Context) (Side, error) { return Local(), nil }}
	}
	m := New()
	defer m.Close()
	m.Start(Order{From: place("one", from), To: place("two", to), Paths: []string{"a.zip/d"}})
	testutil.WaitFor(t, time.Minute, "the job to end", func() bool { return m.Jobs()[0].State.Over() })
	if job := m.Jobs()[0]; job.State != Done || job.Trouble != 0 {
		t.Fatalf("%+v", job)
	}
	if got, err := os.ReadFile(filepath.Join(to, "d", "big")); err != nil || !bytes.Equal(got, big) {
		t.Error("not the content", err)
	}
}
