package session

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

// What another service starts for the client does not inherit the client's
// environment. It fetches it over a local channel that only this user can open,
// so that no value shows up in a command line, a file or a log.

// EnvironmentFlag is followed by the address of the channel on the command
// line of such a server.
const EnvironmentFlag = "--environment-from"

const (
	maxEnvironment     = 16 << 20
	environmentTimeout = startTimeout
)

// offerEnvironment gives env to the first process that asks at l. It closes l.
func offerEnvironment(l proto.Listener, env []string) error {
	limit := time.AfterFunc(environmentTimeout, func() { _ = l.Close() })
	defer limit.Stop()
	rw, err := l.Accept()
	_ = l.Close()
	if err != nil {
		return err
	}
	defer rw.Close()
	stuck := time.AfterFunc(environmentTimeout, func() { _ = rw.Close() })
	defer stuck.Stop()
	if err := sendEnvironment(rw, env); err != nil {
		return err
	}
	// Closing the channel could discard what is not read yet.
	_, err = rw.Read(make([]byte, 1))
	return err
}

// AdoptEnvironment replaces the environment of this process by the one that is
// offered at addr.
func AdoptEnvironment(addr string) error {
	rw, err := proto.Dial(addr)
	if err != nil {
		return err
	}
	defer rw.Close()
	stuck := time.AfterFunc(environmentTimeout, func() { _ = rw.Close() })
	defer stuck.Stop()
	if err := receiveEnvironment(rw); err != nil {
		return err
	}
	_, err = rw.Write([]byte{1})
	return err
}

// sendEnvironment writes env as bytes, because a value need not be UTF-8.
func sendEnvironment(w io.Writer, env []string) error {
	return json.NewEncoder(w).Encode([]byte(strings.Join(env, "\x00")))
}

// receiveEnvironment replaces the environment of this process by the one that
// sendEnvironment has written.
func receiveEnvironment(r io.Reader) error {
	var env []byte
	if err := json.NewDecoder(io.LimitReader(r, maxEnvironment)).Decode(&env); err != nil {
		return errors.New("cannot read the environment") // the cause may quote it
	}
	os.Clearenv()
	for _, kv := range strings.Split(string(env), "\x00") {
		// Windows keeps the current directory of each drive in entries that
		// begin with "=".
		if k, v, ok := strings.Cut(kv, "="); ok && k != "" {
			if err := os.Setenv(k, v); err != nil {
				return errors.New("cannot set the environment")
			}
		}
	}
	return nil
}
