//go:build linux || darwin

package pty

import (
	"os"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

func TestDirOfAProgram(t *testing.T) {
	sub := t.TempDir()
	term, out, _ := start(t, `cd "$SUB" && echo moved; read x; rmdir "$SUB"; echo gone; read x`, "SUB="+sub)
	waitOutput(t, out, "moved")
	want, err := os.Stat(sub)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.Stat(term.Dir()); err != nil || !os.SameFile(want, got) {
		t.Errorf("Dir() = %q, want %q", term.Dir(), sub)
	}
	term.Write([]byte("\n"))
	waitOutput(t, out, "gone")
	testutil.WaitFor(t, wait, "a deleted directory to count as unknown", func() bool { return term.Dir() == "" })
}
