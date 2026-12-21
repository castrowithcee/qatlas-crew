//go:build windows

package proto

import (
	"fmt"
	"io"
	"sync/atomic"
	"testing"

	"golang.org/x/sys/windows"
)

var pipeCounter atomic.Int32

// testAddr returns a pipe name that is unique per test and process.
func testAddr(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("qcrew-test-%d-%d", windows.GetCurrentProcessId(), pipeCounter.Add(1))
}

func listenAs(addr string, foreign bool) (Listener, error) {
	if foreign {
		sid, _ := windows.StringToSid("S-1-5-19")
		return listenPipe(addr, sid)
	}
	return Listen(addr)
}

func dialAs(addr string, foreign bool) (io.ReadWriteCloser, error) {
	if foreign {
		sid, _ := windows.StringToSid("S-1-5-19")
		return dialPipe(addr, sid)
	}
	return Dial(addr)
}
