package scenario

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// program returns the absolute path of the program under test.
func program(t *testing.T) string {
	t.Helper()
	bin := os.Getenv("QCREW_BIN") // relative to the module root
	if bin == "" {
		t.Skip("QCREW_BIN is not set")
	}
	abs, err := filepath.Abs(filepath.Join("..", "..", filepath.FromSlash(bin)))
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func TestVersion(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, program(t), "version").CombinedOutput()
	if err != nil {
		t.Fatalf("qcrew version: %v\n%s", err, out)
	}
	if !strings.HasPrefix(string(out), "qcrew ") || !strings.Contains(string(out), "libghostty-vt 1.") {
		t.Errorf("qcrew version printed %q", out)
	}
}
