package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/store"
	"github.com/castrowithcee/qatlas-crew/internal/testutil"
	"github.com/castrowithcee/qatlas-crew/internal/ui"
)

func TestSessionControlNamesAndEndsPrograms(t *testing.T) {
	l, tr := newHome(t), track(t)
	c := startClient(t, "work", tr)
	c.release()
	c.waitReady()
	tr.waitLive(t, 1)
	c.kill()
	pid := serverPID(t, l, "work")
	control := sessionControl(l, "default")

	programs, err := control.Programs("work")
	if err != nil || len(programs) != 1 || !strings.Contains(programs[0], " in ") {
		t.Fatalf("%q %v", programs, err)
	}
	refuses(t, control)
	if err := control.Restart("work"); err != nil {
		t.Fatal(err)
	}
	waitGone(t, pid)
	tr.waitLive(t, 1) // the program goes on

	pid = serverPID(t, l, "work")
	kill(t, pid)
	waitGone(t, pid)
	if _, err := control.Programs("work"); err == nil {
		t.Error("programs without a server are said to be known")
	}
	want := []ui.SessionInfo{{Name: "work", State: ui.SessionInterrupted}}
	if got, err := control.List(); err != nil || !slices.Equal(got, want) {
		t.Errorf("%v %v", got, err)
	}
	if err := control.Delete("work"); err == nil {
		t.Error("deleted a session whose programs run")
	}
	if err := control.Stop("work"); err != nil {
		t.Fatal(err)
	}
	tr.waitLive(t, 0)
	if err := control.Delete("work"); err != nil {
		t.Fatal(err)
	}
	if got, err := control.List(); err != nil || len(got) != 0 {
		t.Errorf("%v %v", got, err)
	}
}

// refuses checks what cannot be done with the running session "work".
func refuses(t *testing.T, control *ui.Sessions) {
	t.Helper()
	if err := control.Delete("work"); err == nil {
		t.Error("deleted a running session")
	}
	if err := control.Check("WORK"); err == nil {
		t.Error("another spelling is taken")
	}
	if err := control.Check("../x"); err == nil {
		t.Error("an invalid name is taken")
	}
}

// waitState waits until the session is listed in that state.
func waitState(t *testing.T, l store.Layout, name, state string) {
	t.Helper()
	testutil.WaitFor(t, deadline, "session "+name+" "+state, func() bool {
		list, err := sessionInfos(l)
		return err == nil && slices.Contains(list, ui.SessionInfo{Name: name, State: state})
	})
}
