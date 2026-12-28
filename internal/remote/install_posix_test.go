package remote

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The program is replaced only while it is the one that was looked at before.
func TestPosixInstallLeavesAChangedProgram(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the script is for other systems")
	}
	dest := filepath.Join(t.TempDir(), "qcrew")
	if err := os.WriteFile(dest, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	program := []byte("#!/bin/sh\nexit 0\n")
	for _, one := range []struct {
		replaces, says, content string
	}{
		{Sum([]byte("another")), changedThere, "old"}, {Sum([]byte("old")), "", string(program)},
	} {
		cmd := exec.Command("sh", "-c", posixInstall{dest: dest, token: "token", replaces: one.replaces}.commit(Sum(program)))
		cmd.Stdin = bytes.NewReader(program)
		out, err := cmd.CombinedOutput()
		if (err != nil) != (one.says != "") || !strings.Contains(string(out), one.says) {
			t.Errorf("%v: %s", err, out)
		}
		if got, _ := os.ReadFile(dest); string(got) != one.content {
			t.Errorf("the program is %q, want %q", got, one.content)
		}
		if left, _ := filepath.Glob(dest + "?*"); len(left) != 0 {
			t.Errorf("left %q", left)
		}
	}
}
