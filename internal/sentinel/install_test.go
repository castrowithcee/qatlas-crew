package sentinel

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

func TestInstall(t *testing.T) {
	dir := t.TempDir()
	stale := filepath.Join(dir, programPrefix+"stale")
	if err := os.Mkdir(stale, 0o700); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if _, err := install(dir); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	program, err := install(dir)
	if err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Errorf("more than the program is left: %v %v", entries, err)
	}
	want, err := programFiles()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(program, "hook.js"), []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := install(dir); err != nil {
		t.Fatal(err)
	}
	for name, content := range want {
		if b, err := os.ReadFile(filepath.Join(program, name)); err != nil || !bytes.Equal(b, content) {
			t.Errorf("%s differs: %v", name, err)
		}
	}
}

func TestGateRefusesAnOlderNode(t *testing.T) {
	node := needNode(t)
	file := filepath.Join(t.TempDir(), gateFile)
	if err := os.WriteFile(file, []byte(gate(999)), 0o600); err != nil {
		t.Fatal(err)
	}
	var exit *exec.ExitError
	if err := exec.Command(node, file).Run(); !errors.As(err, &exit) || exit.ExitCode() != exitTooOld {
		t.Errorf("got %v", err)
	}
}
