package session

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/pty/holder"
)

// refuseClients answers like a holder without a common protocol version.
func refuseClients(l proto.Listener) {
	const answer = `{"op":"welcome","version":9,"min_version":9,"error":{"code":"version","message":"no common version"}}`
	frame := append(binary.BigEndian.AppendUint32(nil, uint32(len(answer))), 1)
	for {
		rw, err := l.Accept()
		if err != nil {
			return
		}
		_, _ = rw.Read(make([]byte, 1))
		_, _ = rw.Write(append(frame, answer...))
		_, _ = io.Copy(io.Discard, rw) // until the client has read the answer
		rw.Close()
	}
}

// A holder of another version keeps its programs: nothing starts next to it,
// and nothing is deleted.
func TestHolderOfAnotherVersion(t *testing.T) {
	s := testSession(t, "newer")
	write(t, filepath.Join(s.dir(), "saved"))
	addr, err := s.address(HolderCommand)
	if err != nil {
		t.Fatal(err)
	}
	lock, l, err := s.claim(s.holderLock(), addr, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		refuseClients(l)
	}()
	_, startErr := s.Start()
	_, holderErr := s.Holder()
	for what, err := range map[string]error{
		"Start": startErr, "Holder": holderErr, "Restart": s.Restart(), "Stop": s.Stop(), "Delete": s.Delete(),
	} {
		if !errors.Is(err, holder.ErrVersion) || !strings.Contains(err.Error(), "or end process ") {
			t.Errorf("%s: %v", what, err)
		}
	}
	if _, err := os.Stat(filepath.Join(s.dir(), "saved")); err != nil {
		t.Error(err)
	}
	if log, _ := os.ReadFile(s.LogFile()); len(log) > 0 {
		t.Errorf("something was started:\n%s", log)
	}
	if got, err := List(s.layout); err != nil || len(got) != 1 || !got[0].Orphaned {
		t.Errorf("List = %v, %v", got, err)
	}
	l.Close()
	<-ended
}

func TestHolderFilesAreItsOwn(t *testing.T) {
	s := testSession(t, "a")
	server, err := s.address()
	if err != nil {
		t.Fatal(err)
	}
	own, err := s.address(HolderCommand)
	if err != nil {
		t.Fatal(err)
	}
	if own == server || s.holderLock() == s.lockFile() {
		t.Errorf("the holder shares %s or %s", own, s.holderLock())
	}
}
