//go:build windows

package pty

import (
	"errors"
	"os"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows has no signals. Kill goes through the stages of the contract with
// these means, and Result reports the stage as the Unix signal number:
//
//   - hangup (SIGHUP, 1): close the pseudoconsole. Every program attached to
//     it gets CTRL_CLOSE_EVENT.
//   - terminate (SIGTERM, 15): terminate the program itself.
//   - kill (SIGKILL, 9): terminate the job and every descendant of the
//     program, attached to the console or not, in the job or not.
//
// If the program ends after Kill has started, Wait returns ExitCode -1 and
// the signal of the stage in progress. Otherwise ExitCode is the exit code of
// the process and Signal is 0.

const (
	killPoll = 5 * time.Millisecond
	// exitKilled is the exit code that terminated processes get.
	exitKilled = 1
	// jobPIDMax bounds one query of the job's process list.
	jobPIDMax = 1024
)

var (
	procSetInformationJobObject   = kernel32.NewProc("SetInformationJobObject")
	procQueryInformationJobObject = kernel32.NewProc("QueryInformationJobObject")
)

// newJob creates a job whose processes all end when its last handle closes.
func newJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, os.NewSyscallError("CreateJobObject", err)
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	r, _, e := syscall.SyscallN(procSetInformationJobObject.Addr(), uintptr(job),
		windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
	if r == 0 {
		closeHandles(job)
		return 0, os.NewSyscallError("SetInformationJobObject", e)
	}
	return job, nil
}

// jobPIDList is JOBOBJECT_BASIC_PROCESS_ID_LIST with room for jobPIDMax ids.
type jobPIDList struct {
	assigned, listed uint32
	ids              [jobPIDMax]uintptr
}

// jobPIDs returns the ids of the live processes in the job and how many
// there are, which can exceed the ids returned. The caller holds t.mu.
func (t *winTerm) jobPIDs() ([]uint32, int, error) {
	if t.job == 0 {
		return nil, 0, ErrClosed
	}
	l := new(jobPIDList)
	r, _, e := syscall.SyscallN(procQueryInformationJobObject.Addr(), uintptr(t.job),
		windows.JobObjectBasicProcessIdList, uintptr(unsafe.Pointer(l)), unsafe.Sizeof(*l), 0)
	if r == 0 && e != windows.ERROR_MORE_DATA {
		return nil, 0, os.NewSyscallError("QueryInformationJobObject", e)
	}
	ids := l.ids[:min(int(l.listed), jobPIDMax)]
	pids := make([]uint32, len(ids))
	for i, id := range ids {
		pids[i] = uint32(id)
	}
	return pids, int(l.assigned), nil
}

// busy reports whether a process of the job or a descendant of the program
// is still alive. If either cannot be queried it counts as busy, so that
// Kill escalates.
func (t *winTerm) busy() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	_, n, err := t.jobPIDs()
	table, terr := recentTable(time.Now())
	live := 0
	if terr == nil {
		live = len(t.track(table))
	}
	return err != nil || terr != nil || n > 0 || live > 0
}

func (t *winTerm) Kill() error {
	t.killOnce.Do(func() {
		t.killErr = t.endJob()
		<-t.ended
		t.release()
	})
	return t.killErr
}

// endJob runs the stages until no process of the job is left.
func (t *winTerm) endJob() error {
	stages := []struct {
		sig syscall.Signal
		run func()
	}{
		{syscall.SIGHUP, t.closeConsole},
		{syscall.SIGTERM, func() { _ = windows.TerminateProcess(t.proc, exitKilled) }},
		{syscall.SIGKILL, t.terminateAll},
	}
	for _, s := range stages {
		if !t.busy() {
			return nil
		}
		t.stage.Store(int32(s.sig))
		s.run()
		t.waitGone(KillStageTimeout)
	}
	if t.busy() {
		return errors.New("pty: processes of the job are left after kill")
	}
	return nil
}

// terminateAll ends the job and every descendant of the program: a process
// can leave the job, for example when a job above ours allows breakaway.
func (t *winTerm) terminateAll() {
	_ = windows.TerminateJobObject(t.job, exitKilled)
	t.mu.Lock()
	defer t.mu.Unlock()
	t.terminateTree()
}

func (t *winTerm) waitGone(d time.Duration) {
	end := time.Now().Add(d)
	for time.Now().Before(end) && t.busy() {
		time.Sleep(killPoll)
	}
}

// release closes the console and every handle of the terminal.
func (t *winTerm) release() {
	t.closeConsole()
	select {
	case <-t.conClosed:
	case <-time.After(KillStageTimeout):
		// Closing the console waits for its output to be read. With nobody
		// reading, closing our end lets it finish.
	}
	_ = t.outPipe.Close()
	<-t.conClosed
	_ = t.inPipe.Close()
	t.mu.Lock()
	defer t.mu.Unlock()
	closeHandles(t.job, t.proc)
	t.job, t.proc = 0, 0
}
