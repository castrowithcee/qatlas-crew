//go:build unix

package session

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

func TestLongDataDirectory(t *testing.T) {
	s := testSession(t, strings.Repeat("n", maxName))
	room := maxSocketPath - len("/run/") - len(shortHash("x")+".sock")
	l := store.Layout{Root: s.layout.Root + "/" + strings.Repeat("d", room-len(s.layout.Root)-1)}
	if err := l.Ensure(); err != nil {
		t.Fatal(err)
	}
	fits, err := Open(l, s.name)
	if err != nil {
		t.Fatal(err)
	}
	addr, err := fits.address()
	if err != nil {
		t.Fatal(err)
	}
	ln, err := proto.Listen(addr) // the system agrees with the limit
	if err != nil {
		t.Fatal(err)
	}
	ln.Close()

	long, err := Open(store.Layout{Root: l.Root + "d"}, s.name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := long.Start(); err == nil || !strings.Contains(err.Error(), "QCREW_HOME") {
		t.Errorf("Start = %v", err)
	}
}
