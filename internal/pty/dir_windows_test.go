//go:build windows

package pty

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// waitDir waits until ok accepts the directory, which may be spelled in
// another way than want.
func waitDir(t *testing.T, want string, ok func() []string) {
	t.Helper()
	info, err := os.Stat(want)
	if err != nil {
		t.Fatal(err)
	}
	testutil.WaitFor(t, wait, "the directory "+want, func() bool {
		for _, dir := range ok() {
			if st, err := os.Stat(dir); err == nil && os.SameFile(info, st) {
				return true
			}
		}
		return false
	})
}

func TestDirOfAProgram(t *testing.T) {
	sub := filepath.Join(t.TempDir(), "with space")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	term, out, _ := startCommand(t, []string{"cmd.exe", "/d", "/q"})
	waitOutput(t, out, ">")
	term.Write([]byte("cd /d \"" + sub + "\"\r"))
	waitDir(t, sub, func() []string { return []string{term.Dir()} })
}

// The default shell reports where its prompt is, and keeps the directory of
// its process up to date.
func TestDefaultShellReportsItsDirectory(t *testing.T) {
	home := t.TempDir()
	sub := filepath.Join(home, "sub")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	term, err := Start(Options{Dir: home, Env: []string{
		"USERPROFILE=" + home, "HOME=" + home, "POWERSHELL_UPDATECHECK=Off", "POWERSHELL_TELEMETRY_OPTOUT=1",
	}})
	term, out, _ := track(t, term, err)
	reported := func() (dirs []string) {
		for _, part := range strings.Split(out.String(), "\x1b]9;9;")[1:] {
			if i := strings.IndexAny(part, "\x07\x1b"); i >= 0 {
				dirs = append(dirs, part[:i])
			}
		}
		return dirs
	}
	waitDir(t, home, reported)
	term.Write([]byte("Set-Location sub\r"))
	waitDir(t, sub, reported)
	waitDir(t, sub, func() []string { return []string{term.Dir()} })
	if p, err := term.Foreground(); err != nil || len(p.Args) != 1 {
		t.Errorf("the waiting shell is %+v, %v", p, err)
	}
}
