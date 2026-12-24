package machines

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/client"
	"github.com/castrowithcee/qatlas-crew/internal/client/clienttest"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/state"
	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

const (
	// envSSH is a folder in which each process of the test program that stands in
	// for ssh leaves a file named after its id.
	envSSH = "QCREW_TEST_MACHINES_SSH"
	// envHangs lets it say nothing.
	envHangs = "QCREW_TEST_MACHINES_HANGS"
	// deadline is only for a machine under heavy load.
	deadline = time.Minute
)

func TestMain(m *testing.M) {
	if dir := os.Getenv(envSSH); dir != "" {
		os.Exit(fakeSSH(dir))
	}
	os.Exit(m.Run())
}

// fakeSSH is ssh with a server behind it that has an empty session.
func fakeSSH(dir string) int {
	if err := os.WriteFile(filepath.Join(dir, strconv.Itoa(os.Getpid())), nil, 0o600); err != nil {
		return 1
	}
	if os.Getenv(envHangs) != "" {
		time.Sleep(time.Hour)
	}
	_, _ = os.Stdout.WriteString("\nqcrew-remote-ready:1\n")
	conn, err := proto.ServerHandshake(struct {
		io.Reader
		io.Writer
		io.Closer
	}{os.Stdin, os.Stdout, os.Stdin}, proto.Hello{
		Version: proto.Version, MinVersion: proto.MinVersion, Program: "fake", Capabilities: []string{proto.CapBackground},
	})
	for err == nil {
		var in *proto.Incoming
		if in, err = conn.Recv(); err == nil {
			var res json.RawMessage
			if res, err = json.Marshal(api.State{}); err == nil {
				err = conn.Send(&proto.Message{Kind: proto.KindResponse, ID: in.Message.ID, Result: res})
			}
		}
	}
	return 0
}

// The program itself is started as ssh, without an artificial clock.
func TestNoProcessIsLeft(t *testing.T) {
	for name, hangs := range map[string]string{"connected": "", "connecting": "1"} {
		t.Run(name, func(t *testing.T) {
			dir, l := t.TempDir(), store.Layout{Root: t.TempDir()}
			t.Setenv(envSSH, dir)
			t.Setenv(envHangs, hangs)
			for _, name := range []string{"one", "two"} {
				if _, err := remote.Add(l, name, name+".example.com", ""); err != nil {
					t.Fatal(err)
				}
			}
			_, conn := clienttest.Start(t, func(s *state.Session) { s.NewSpace("own", "") })
			own, err := client.Attach(conn, room, "")
			if err != nil {
				t.Fatal(err)
			}
			m := New(Options{Layout: l, Own: own, Size: room, Dial: func(ctx context.Context, to remote.Machine, start bool) (*proto.Conn, error) {
				ssh := remote.SSH{Target: to.Target, Layout: l, Program: os.Args[0]}
				if start {
					return ssh.Connect(ctx, to.Session, proto.CapBackground)
				}
				return ssh.Join(ctx, to.Session, proto.CapBackground)
			}})
			t.Cleanup(m.Close)
			until := func(what string, ok func() bool) {
				t.Helper()
				testutil.WaitFor(t, deadline, what, func() bool { m.Sync(); return ok() })
			}
			until("two processes", func() bool { return len(pids(t, dir)) >= 2 })
			if hangs == "" {
				until("the connections", func() bool {
					all := m.Machines()
					return all[1].State == Connected && all[2].State == Connected
				})
			}
			if _, err := remote.Remove(l, "one"); err != nil {
				t.Fatal(err)
			}
			until("the end of one process", func() bool { return len(m.Machines()) == 2 && alive(t, dir) <= 1 })
			m.Close()
			if n := alive(t, dir); n != 0 {
				t.Errorf("%d processes are left", n)
			}
		})
	}
}

func pids(t *testing.T, dir string) (out []int) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, pid)
	}
	return out
}

func alive(t *testing.T, dir string) (n int) {
	t.Helper()
	for _, pid := range pids(t, dir) {
		if testutil.Alive(pid) {
			n++
		}
	}
	return n
}
