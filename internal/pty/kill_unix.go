//go:build unix

package pty

import (
	"errors"
	"os"
	"slices"
	"syscall"
	"time"
	"unsafe"
)

const killPoll = 5 * time.Millisecond

func (t *unixTerm) Kill() error {
	t.killOnce.Do(func() {
		for _, sig := range []syscall.Signal{syscall.SIGHUP, syscall.SIGTERM, syscall.SIGKILL} {
			targets := t.targets()
			if len(targets) == 0 {
				break
			}
			for _, tg := range targets {
				_ = syscall.Kill(tg, sig) // already gone is fine
			}
			t.waitGone(KillStageTimeout)
		}
		<-t.ended
		if err := t.master.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
			t.killErr = err
		}
	})
	return t.killErr
}

// targets returns what is still alive of the session: pids (positive) or
// process groups (negative), the started program first.
func (t *unixTerm) targets() []int {
	fg, _ := t.foregroundGroup()
	return leaderFirst(sessionTargets(t.pid, fg), t.pid)
}

// leaderFirst moves the leader to the front. Signalled after a child, a shell
// could still see the child die and exit normally instead of by the signal.
func leaderFirst(targets []int, leader int) []int {
	if i := slices.Index(targets, leader); i > 0 {
		targets[0], targets[i] = targets[i], targets[0]
	}
	return targets
}

// foregroundGroup returns the foreground process group of the terminal. It
// uses SyscallConn because Fd would switch the master to blocking mode and
// Close could no longer wake a pending Read.
func (t *unixTerm) foregroundGroup() (int, error) {
	rc, err := t.master.SyscallConn()
	if err != nil {
		return 0, err
	}
	var pgrp int32
	var errno syscall.Errno
	if err := rc.Control(func(fd uintptr) {
		_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TIOCGPGRP, uintptr(unsafe.Pointer(&pgrp)))
	}); err != nil {
		return 0, err
	}
	if errno != 0 {
		return 0, errno
	}
	return int(pgrp), nil
}

func (t *unixTerm) waitGone(d time.Duration) {
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if len(t.targets()) == 0 {
			return
		}
		time.Sleep(killPoll)
	}
}

// groupTargets lists the live process groups among the leader's and the
// foreground one. A group counts as alive if signal 0 reaches it.
func groupTargets(leader, fg int) []int {
	var out []int
	for _, g := range []int{leader, fg} {
		if g > 0 && syscall.Kill(-g, 0) == nil && !contains(out, -g) {
			out = append(out, -g)
		}
	}
	return out
}

func contains(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
