package proto

import (
	"bytes"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// testDeadline bounds every wait in these tests. Tests wait on channels with
// it and never sleep for a fixed time.
const testDeadline = 10 * time.Second

func waitCh[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(testDeadline):
		t.Fatal("timed out waiting for a result")
		panic("unreachable")
	}
}

// hexDump renders bytes as lines of 16 bytes in hex, so example files diff as text.
func hexDump(b []byte) string {
	var sb strings.Builder
	for len(b) > 0 {
		n := min(16, len(b))
		sb.WriteString(hex.EncodeToString(b[:n]) + "\n")
		b = b[n:]
	}
	return sb.String()
}

func unhex(t *testing.T, text string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.Join(strings.Fields(text), ""))
	if err != nil {
		t.Fatalf("example file is not hex: %v", err)
	}
	return b
}

// example compares got with the example file testdata/name and returns the
// file's content. QCREW_SNAP_UPDATE=1 rewrites the file first.
func example(t *testing.T, name, got string) string {
	t.Helper()
	path := filepath.Join("testdata", name)
	if os.Getenv("QCREW_SNAP_UPDATE") == "1" {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(want)) != strings.TrimSpace(got) {
		t.Errorf("%s differs from the current encoding:\nfile:\n%s\nnow:\n%s", name, want, got)
	}
	return string(want)
}

func frameBytes(t *testing.T, ft FrameType, payload []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := WriteFrame(&buf, ft, payload); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
