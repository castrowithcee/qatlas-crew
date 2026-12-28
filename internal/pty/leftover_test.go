package pty

import (
	"slices"
	"testing"
)

func TestCrewVars(t *testing.T) {
	env := "SECRET=x\x00QCREW_SESSION=s\x00QCREW_PANE_ID=p1\x00QCREW_PANE_IDX=no\x00\x00QCREW_PANE_ID=late\x00"
	if s, p := crewVars([]byte(env)); s != "s" || p != "p1" {
		t.Errorf("got %q, %q", s, p)
	}
}

func TestCrewOwnAndService(t *testing.T) {
	const exe = "/opt/bin/qcrew"
	for _, c := range []struct {
		args    []string
		own     bool
		service string
	}{
		{[]string{exe, "server", "s"}, true, "qcrew"},
		{[]string{exe, "holder", "s"}, true, "qcrew"},
		{[]string{"qcrew", "report"}, true, ""},
		{[]string{exe, "server", "inner"}, false, "qcrew"},
		{[]string{"/tmp/dev/qcrew", "server", "s"}, false, "qcrew"},
		{[]string{"tmux", "new"}, false, "tmux"},
		{[]string{"SCREEN"}, false, "screen"},
		{[]string{"/usr/bin/ssh-agent", "-s"}, false, "ssh-agent"},
		{[]string{"gpg-agent", "--daemon"}, false, "gpg-agent"},
		{[]string{"-bash"}, false, ""},
	} {
		var p Leftover
		p.describe(c.args)
		if own := crewOwn(c.args, exe, "s"); own != c.own || p.Service != c.service {
			t.Errorf("%q: own %v, service %q", c.args, own, p.Service)
		}
	}
}

func TestGroupLeftovers(t *testing.T) {
	proc := func(pid, parent int, pane string) Leftover {
		return Leftover{ID: ProcessID{PID: pid, Start: uint64(pid)}, Parent: parent, Pane: pane}
	}
	found := []Leftover{proc(10, 1, "a"), proc(11, 10, "a"), proc(12, 11, "a"), proc(13, 10, "b")}
	group(found)
	var got []int
	for _, p := range found {
		got = append(got, p.Group)
	}
	if !slices.Equal(got, []int{10, 10, 10, 13}) {
		t.Errorf("groups %v", got)
	}
}
