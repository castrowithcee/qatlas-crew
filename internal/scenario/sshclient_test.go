package scenario

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	uiclient "github.com/castrowithcee/qatlas-crew/internal/client"
	manager "github.com/castrowithcee/qatlas-crew/internal/client/machines"
	"github.com/castrowithcee/qatlas-crew/internal/client/transfer"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/session"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

var sshCapabilities = []string{proto.CapFilesCopy, proto.CapFilesUndo, proto.CapFilesTrash, proto.CapFilesArchive,
	proto.CapFilesUsage, proto.CapFilesPermissions, proto.CapFilesSecurity, proto.CapGitBlame, proto.CapGitClone,
	proto.CapGitCompare}

// sshClient is what the user interface has: one connection to each machine, here and over ssh.
type sshClient struct {
	t      *testing.T
	m      *manager.Manager
	layout store.Layout
	farID  string
}

func sshDial(layout store.Layout, to remote.Machine) remote.SSH {
	return remote.SSH{Target: to.Target, Config: to.SSHConfig, Layout: layout, Managed: true}
}

// newSSHClient attaches to the server here and to the saved machines of here.
func newSSHClient(t *testing.T, here *machine) *sshClient {
	t.Helper()
	layout := store.Layout{Root: filepath.Join(here.root, "crew")}
	local, err := session.Open(layout, session.Default)
	if err != nil {
		t.Fatal(err)
	}
	dial := func(ctx context.Context, to remote.Machine, start bool) (*proto.Conn, error) {
		if to.ID == manager.Own {
			return local.Connect(sshCapabilities...)
		}
		if start {
			return sshDial(layout, to).Connect(ctx, to.Session, sshCapabilities...)
		}
		return sshDial(layout, to).Join(ctx, to.Session, sshCapabilities...)
	}
	extra := func(ctx context.Context, to remote.Machine, _ bool) (*proto.Conn, error) {
		caps := []string{proto.CapTransfer, proto.CapFileSums, proto.CapFilesReadable}
		if to.ID == manager.Own {
			return local.Connect(caps...)
		}
		ssh := sshDial(layout, to)
		ssh.Apart = true
		return ssh.Join(ctx, to.Session, caps...)
	}
	conn, err := local.Connect(sshCapabilities...)
	if err != nil {
		t.Fatal(err)
	}
	size := api.Size{Cols: 80, Rows: 24}
	own, err := uiclient.Attach(conn, size, here.root)
	if err != nil {
		t.Fatal(err)
	}
	c := &sshClient{t: t, layout: layout,
		m: manager.New(manager.Options{Layout: layout, Dial: dial, DialExtra: extra, Own: own, Size: size, Dir: here.root})}
	t.Cleanup(c.m.Close)
	saved := c.m.Saved()
	if len(saved) != 1 {
		t.Fatalf("%d saved machines", len(saved))
	}
	c.farID = saved[0].ID
	return c
}

// wait syncs until done.
func (c *sshClient) wait(what string, done func() bool) {
	c.t.Helper()
	limit := time.After(deadline)
	for !done() {
		select {
		case <-c.m.Wake():
		case <-limit:
			c.t.Fatalf("timed out after %s waiting for %s: %+v", deadline, what, c.m.Selected())
		}
		c.m.Sync()
	}
}

// choose selects a machine and waits until it is connected.
func (c *sshClient) choose(id string) {
	c.t.Helper()
	if err := c.m.Select(id); err != nil {
		c.t.Fatal(err)
	}
	c.m.Sync()
	c.wait("the connection", func() bool { s := c.m.Selected(); return s.ID == id && s.State == manager.Connected })
}

// call sends a request to the selected machine and decodes its result.
func (c *sshClient) call(method string, params, result any) {
	c.t.Helper()
	var raw json.RawMessage
	var failed error
	answered := false
	c.m.Selected().Client.Call(method, params, func(r json.RawMessage, err error) { raw, failed, answered = r, err, true })
	c.wait("the answer to "+method, func() bool { return answered })
	if failed == nil && result != nil {
		failed = json.Unmarshal(raw, result)
	}
	if failed != nil {
		c.t.Fatalf("%s: %v", method, failed)
	}
}

// job starts a job on files and waits for its end, which has to be a success.
func (c *sshClient) job(method string, params any) (state api.FileJob) {
	c.t.Helper()
	var started api.FileJobStarted
	c.call(method, params, &started)
	if started.Job == "" {
		c.t.Fatalf("%s started no job", method)
	}
	c.wait("the job of "+method, func() bool {
		state = api.FileJob{}
		c.call(api.MethodFilesJobRead, api.FileJobRef{Job: started.Job}, &state)
		return state.Done
	})
	if state.Failed || state.LeftCount > 0 || state.UnreadCount > 0 {
		c.t.Fatalf("%s: %+v", method, state)
	}
	return state
}

// place is a folder of a machine for a comparison.
func (c *sshClient) place(id, root string) transfer.Place {
	c.t.Helper()
	dial, err := c.m.Extra(id)
	if err != nil {
		c.t.Fatal(err)
	}
	return transfer.Place{Machine: id, Name: "machine " + id, At: api.FilesAt{Root: root},
		Open: func(ctx context.Context) (transfer.Side, error) {
			conn, err := dial(ctx)
			if err != nil {
				return nil, err
			}
			return transfer.Over(conn)
		}}
}
