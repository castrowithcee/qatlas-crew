package remote

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// shared returns a target with a shared connection and counts how often ssh is run for it.
func shared(t *testing.T, mode string) (SSH, func() int) {
	t.Helper()
	s := fake(t, mode)
	s.Managed = true
	if !s.Shares() {
		t.Skip("no shared connection here")
	}
	seen := filepath.Join(t.TempDir(), "seen")
	t.Setenv(envSeen, seen)
	return s, func() int {
		b, err := os.ReadFile(seen)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Count(string(b), "\n")
	}
}

func TestProxy(t *testing.T) {
	for _, test := range []struct {
		mode  string
		want  error
		calls int
	}{
		{"proxy:auth", ErrAuthRequired, 2},
		{"proxy:unknown-key", ErrHostKeyUnknown, 2},
		{"proxy:unreachable", ErrUnreachable, 2},
		{"hidden", ErrUnreachable, 2},
		{"auth", ErrAuthRequired, 1},
		{"unreachable", ErrUnreachable, 1},
	} {
		t.Run(test.mode, func(t *testing.T) {
			s, calls := shared(t, test.mode)
			if _, err := s.Connect(context.Background(), "main"); !errors.Is(err, test.want) || calls() != test.calls {
				t.Errorf("%v after %d calls, want %v after %d", err, calls(), test.want, test.calls)
			}
		})
	}
}

func TestProxyNotShared(t *testing.T) {
	for name, change := range map[string]func(*SSH){
		"apart": func(s *SSH) { s.Apart = true },
		"plain": func(s *SSH) { s.Managed = false },
	} {
		t.Run(name, func(t *testing.T) {
			s, calls := shared(t, "hidden")
			change(&s)
			if _, err := s.Connect(context.Background(), "main"); !errors.Is(err, ErrUnreachable) || calls() != 1 {
				t.Errorf("%v after %d calls", err, calls())
			}
		})
	}
}

func TestProxySecond(t *testing.T) {
	s, calls := shared(t, "proxy:run")
	body := bytes.Repeat([]byte("input\n"), 50_000)
	var out bytes.Buffer
	if err := s.run(context.Background(), "cmd", bytes.NewReader(body), &out); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), body) || calls() != 2 {
		t.Errorf("%d of %d bytes after %d calls", out.Len(), len(body), calls())
	}

	s, calls = shared(t, "proxy:serve")
	conn, err := s.Connect(context.Background(), "main")
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
	if calls() != 2 {
		t.Errorf("%d calls", calls())
	}
}
