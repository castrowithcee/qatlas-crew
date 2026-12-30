//go:build unix

package scenario

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
)

// rootClient is a connection to the server of the new user, through its bridge as from another machine.
type rootClient struct {
	h    *rootHost
	conn *proto.Conn
	last uint64
	stop func() // ends the connection, so that a read returns
}

type bridged struct {
	io.Reader
	io.WriteCloser
}

// connect starts a bridge as the user of the server, which starts the server if none runs, and attaches.
func (h *rootHost) connect() *rootClient {
	h.t.Helper()
	home := filepath.Join(h.base, "home")
	cmd := exec.Command("sudo", "-n", "-u", h.name, "env", "-i",
		"HOME="+home, "QCREW_HOME="+filepath.Join(home, "crew"), "USER="+h.name, "LOGNAME="+h.name,
		"SHELL=/bin/sh", "PATH=/usr/bin:/bin:/usr/sbin:/sbin",
		"/bin/sh", "-c", `cd "$HOME" && umask 022 && exec "$@"`, "sh",
		filepath.Join(h.base, "qcrew"), "remote-bridge", "default")
	var said bytes.Buffer
	cmd.Stderr, cmd.WaitDelay = &said, time.Minute
	in, err := cmd.StdinPipe()
	if err != nil {
		h.t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		h.t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		h.t.Fatal(err)
	}
	c := &rootClient{h: h, stop: func() { _ = in.Close(); _ = out.Close() }}
	t := h.t
	t.Cleanup(func() { c.stop(); _ = cmd.Wait() })
	limit := time.AfterFunc(deadline, c.stop)
	defer limit.Stop()
	r := bufio.NewReader(out)
	if err := skipToBridge(r); err != nil {
		t.Fatalf("bridge: %v\n%s", err, said.String())
	}
	c.conn, err = proto.ClientHandshake(bridged{r, in}, proto.Hello{Version: proto.Version, MinVersion: proto.MinVersion,
		Capabilities: []string{proto.CapFilesSudo, proto.CapFilesPermissions, proto.CapFilesCopy, proto.CapFilesUndo,
			proto.CapFilesTrash, proto.CapFilesRenameMany}, Program: "scenario"})
	if err != nil {
		t.Fatalf("handshake: %v\n%s", err, said.String())
	}
	c.must(api.MethodClientAttach, api.Size{Cols: 80, Rows: 24}, nil)
	return c
}

// call sends a request and waits for its answer. Neither is logged, as one holds the password.
func (c *rootClient) call(method string, params any) (json.RawMessage, error) {
	c.h.t.Helper()
	b, err := json.Marshal(params)
	if err != nil {
		c.h.t.Fatal(err)
	}
	c.last++
	limit := time.AfterFunc(deadline, c.stop)
	defer limit.Stop()
	err = c.conn.Send(&proto.Message{Kind: proto.KindRequest, ID: c.last, Method: method, Params: b,
		Secret: method == api.MethodSudoAnswer})
	for err == nil {
		var in *proto.Incoming
		if in, err = c.conn.Recv(); err != nil {
			break
		}
		if m := in.Message; m != nil && m.ID == c.last && (m.Kind == proto.KindResponse || m.Kind == proto.KindError) {
			if m.Error != nil {
				return nil, m.Error
			}
			return m.Result, nil
		}
	}
	c.h.t.Fatalf("no answer to %s within %s: %v", method, deadline, err)
	return nil, err
}

// must is a request that works. It returns the answer as it came.
func (c *rootClient) must(method string, params, result any) string {
	c.h.t.Helper()
	raw, err := c.call(method, params)
	if err == nil && result != nil {
		err = json.Unmarshal(raw, result)
	}
	if err != nil {
		c.h.t.Fatalf("%s: %v", method, err)
	}
	return string(raw)
}

func (c *rootClient) sudoSays(method string, params any) (out api.SudoState) {
	c.h.t.Helper()
	c.must(method, params, &out)
	return out
}

func (c *rootClient) openSudo(keep string) {
	c.h.t.Helper()
	if got := c.sudoSays(api.MethodSudoStart, api.SudoStart{Keep: keep}); got.Status != api.SudoAsksPassword || got.Again {
		c.h.t.Fatalf("start of sudo: %+v, want a question for the password", got)
	}
	got := c.sudoSays(api.MethodSudoAnswer, api.SudoAnswer{Password: []byte(c.h.password)})
	if got.Status != api.SudoOpen || got.Keep != keep {
		c.h.t.Fatalf("sudo did not take the right password: %+v", got)
	}
}

// failSudo types a wrong password until sudo gives up.
func (c *rootClient) failSudo() {
	c.h.t.Helper()
	c.sudoSays(api.MethodSudoStart, api.SudoStart{Keep: api.SudoConnection})
	wrong := api.SudoAnswer{Password: []byte(c.h.wrong)}
	for range 2 {
		if got := c.sudoSays(api.MethodSudoAnswer, wrong); got.Status != api.SudoAsksPassword || !got.Again {
			c.h.t.Fatalf("after a wrong password: %+v", got)
		}
	}
	c.wantCode(api.CodeSudoWrong, api.MethodSudoAnswer, wrong)
}

func (c *rootClient) waitClosed() {
	c.h.t.Helper()
	testutil.WaitFor(c.h.t, deadline, "the end of sudo", func() bool {
		return c.sudoSays(api.MethodSudoState, nil).Status == api.SudoClosed
	})
}

func (h *rootHost) at(rel string) api.FilesAt {
	return api.FilesAt{Root: filepath.Join(h.base, "work"), Path: rel}
}

// binned is the entry of the trash of root that was at rel.
func (h *rootHost) binned(list api.Trash, rel string) api.TrashEntryAt {
	h.t.Helper()
	for _, e := range list.Entries {
		if e.Root && e.From == filepath.Join(h.base, "work", rel) {
			return e.TrashEntryAt
		}
	}
	h.t.Fatalf("%s is not in the trash of root: %+v", rel, list.Entries)
	return api.TrashEntryAt{}
}

// answered is what an answer says about an action.
type answered struct {
	code, raw string
	Job, Undo string
	Status    string
	Text      string
	Sudo      bool
	Failed    bool
	Reason    string
	NoRights  bool `json:"no_rights"`
	LeftCount int  `json:"left_count"`
	Entries   []struct {
		Name, Status, Reason string
		NoRights             bool `json:"no_rights"`
	}
}

// act does an action, to its end if it is a job, and sums up how it went in code: empty, the code of the error,
// "no_rights" also if the answer says so of an entry, or else why something failed.
func (c *rootClient) act(a rootAction, sudo bool) (out answered) {
	c.h.t.Helper()
	raw, err := c.call(a.method, a.params(c, sudo))
	var e *proto.Error
	if errors.As(err, &e) {
		return answered{code: e.Code, raw: e.Message}
	}
	read := func() {
		out = answered{raw: string(raw)}
		if err := json.Unmarshal(raw, &out); err != nil {
			c.h.t.Fatalf("%s: %v in %s", a.method, err, raw)
		}
	}
	if read(); out.Job != "" {
		job := out.Job
		testutil.WaitFor(c.h.t, deadline, "the job of "+a.name, func() bool {
			var state api.FileJob
			raw = json.RawMessage(c.must(api.MethodFilesJobRead, api.FileJobRef{Job: job}, &state))
			return state.Done
		})
		read()
	}
	switch {
	case out.NoRights:
		out.code = api.CodeNoRights
	case out.Failed:
		out.code = "failed: " + out.Reason
	case out.LeftCount > 0:
		out.code = "left out"
	}
	for _, one := range out.Entries {
		switch {
		case one.NoRights:
			out.code = api.CodeNoRights
		case out.code == "" && (one.Status == api.FileFailed || one.Status == api.FileNoTrash):
			out.code = one.Status + ": " + one.Reason
		}
	}
	return out
}
