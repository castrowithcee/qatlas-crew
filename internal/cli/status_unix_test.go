//go:build !windows

package cli

import (
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/remote"
)

func TestWhichCommandsTakeAMachine(t *testing.T) {
	here, there := otherMachine(t)
	startSession(t, there, "work")
	if _, err := remote.Add(here, "build", "dev@example.com", "work"); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"status"}, {"status", "server"}, {"status", "client"}, {"config", "check"},
		{"config", "reset-keys"}, {"config", "defaults"}} {
		_, said := ctl(t, "", 2, append(args, "--machine", "build")...)
		says(t, said, "leave out --machine")
	}
	out, _ := ctl(t, "", 0, "config", "reload", "--machine", "build")
	says(t, out, "config: ok")
	out, _ = ctl(t, "", 0, "agent", "rules", "--machine", "build")
	says(t, out, "claude")
	out, _ = ctl(t, "", 0, "agent", "reload-rules", "--machine", "build")
	says(t, out, "claude")
}
