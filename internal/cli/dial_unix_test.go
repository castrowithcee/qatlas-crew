//go:build !windows

package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	manager "github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/session"
)

// Copying files starts no server, asks for nothing and uses an ssh of its own, except where only the shared one works.
func TestExtraConnections(t *testing.T) {
	here, there := otherMachine(t)
	s, err := session.Open(here, session.Default)
	if err != nil {
		t.Fatal(err)
	}
	dial := extraDialer(s, here)
	far := remote.Machine{ID: "x", Target: "dev@example.com", Session: session.Default}
	if conn, err := dial(context.Background(), far, true); !errors.Is(err, remote.ErrNotRunning) || runs(t, there, session.Default) {
		t.Fatalf("%v, %v", conn, err)
	}
	if _, err := dial(context.Background(), remote.Machine{ID: manager.Own}, true); !errors.Is(err, session.ErrUnknown) {
		t.Errorf("here: %v", err)
	}
	says(t, machine(t, 0, "add", "dev@example.com"), "Saved machine")
	calls := filepath.Join(os.Getenv("FAR"), "calls")
	for target, want := range map[string][]bool{"dev@example.com": {true}, "locked.example.com": {true, false}} {
		if err := os.Truncate(calls, 0); err != nil {
			t.Fatal(err)
		}
		far.Target = target
		conn, err := dial(context.Background(), far, false)
		if err == nil {
			if !conn.Agreed().Has(proto.CapTransfer) {
				t.Errorf("%s: %+v", target, conn.Agreed())
			}
			err = conn.Close()
		} else if errors.Is(err, remote.ErrAuthRequired) == (len(want) == 2) {
			err = nil
		}
		if err != nil {
			t.Errorf("%s: %v", target, err)
		}
		b, _ := os.ReadFile(calls)
		lines := strings.Split(strings.TrimSpace(string(b)), "\n")
		if len(lines) != len(want) {
			t.Fatalf("%s: %q", target, lines)
		}
		for i, apart := range want {
			if strings.Contains(lines[i], "-S none") != apart || !strings.Contains(lines[i], "BatchMode=yes") {
				t.Errorf("%s: call %d is %q", target, i, lines[i])
			}
		}
	}
}

func TestExtraConnectionOfRemote(t *testing.T) {
	here, _ := otherMachine(t)
	says(t, machine(t, 0, "add", "dev@example.com"), "Saved machine")
	alone := &far{ssh: sshTo(here, "dev@example.com", ""), session: session.Default}
	conn, err := alone.extra(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !conn.Agreed().Has(proto.CapTransfer) {
		t.Errorf("%+v", conn.Agreed())
	}
	if err := conn.Close(); err != nil {
		t.Error(err)
	}
}
