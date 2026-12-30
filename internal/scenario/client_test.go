package scenario

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// runnerOnly reports whether a scenario that the variable name switches on is to run. The switch alone is not enough:
// outside of a runner it is an error, so that setting it by mistake changes nothing.
func runnerOnly(getenv func(string) string, name, does string) (bool, error) {
	switch {
	case getenv(name) != "1":
		return false, nil
	case getenv("GITHUB_ACTIONS") != "true":
		return false, errors.New(name + " is only for a GitHub runner: " + does)
	}
	return true, nil
}

// client is a connection to a server through its bridge, as from another machine.
type client struct {
	t    func() *testing.T // the test that hears of a failure
	conn *proto.Conn
	last uint64
	stop func() // ends the connection, so that a read returns
}

type bridged struct {
	io.Reader
	io.WriteCloser
}

// dial starts the bridge cmd and attaches with the capabilities caps.
func dial(t func() *testing.T, cmd *exec.Cmd, caps ...string) *client {
	t().Helper()
	var said bytes.Buffer
	cmd.Stderr, cmd.WaitDelay = &said, time.Minute
	in, err := cmd.StdinPipe()
	if err != nil {
		t().Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t().Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t().Fatal(err)
	}
	c := &client{t: t, stop: func() { _ = in.Close(); _ = out.Close() }}
	t().Cleanup(func() { c.stop(); _ = cmd.Wait() })
	limit := time.AfterFunc(deadline, c.stop)
	defer limit.Stop()
	r := bufio.NewReader(out)
	if err := skipToBridge(r); err != nil {
		t().Fatalf("bridge: %v\n%s", err, said.String())
	}
	c.conn, err = proto.ClientHandshake(bridged{r, in}, proto.Hello{Version: proto.Version, MinVersion: proto.MinVersion,
		Capabilities: caps, Program: "scenario"})
	if err != nil {
		t().Fatalf("handshake: %v\n%s", err, said.String())
	}
	c.must(api.MethodClientAttach, api.Size{Cols: 80, Rows: 24}, nil)
	return c
}

// skipToBridge reads what the bridge writes before the protocol.
func skipToBridge(r io.ByteReader) error {
	var line []byte
	for range 64 << 10 {
		b, err := r.ReadByte()
		if err != nil {
			return fmt.Errorf("%w after %q", err, line)
		}
		if b != '\n' {
			line = append(line, b)
			continue
		}
		if string(line) == "qcrew-remote-ready:1" {
			return nil
		}
		line = line[:0]
	}
	return fmt.Errorf("the bridge does not get ready")
}

// call sends a request and waits for its answer. Neither is logged, as one may hold a password.
func (c *client) call(method string, params any) (json.RawMessage, error) {
	c.t().Helper()
	b, err := json.Marshal(params)
	if err != nil {
		c.t().Fatal(err)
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
	c.t().Fatalf("no answer to %s within %s: %v", method, deadline, err)
	return nil, err
}

// must is a request that works. It returns the answer as it came.
func (c *client) must(method string, params, result any) string {
	c.t().Helper()
	raw, err := c.call(method, params)
	if err == nil && result != nil {
		err = json.Unmarshal(raw, result)
	}
	if err != nil {
		c.t().Fatalf("%s: %v", method, err)
	}
	return string(raw)
}
