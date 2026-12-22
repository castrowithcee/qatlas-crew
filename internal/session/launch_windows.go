//go:build windows

package session

import (
	"crypto/rand"
	"fmt"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-crew/internal/proto"
)

var (
	kernel32                      = windows.NewLazySystemDLL("kernel32.dll")
	procIsProcessInJob            = kernel32.NewProc("IsProcessInJob")
	procQueryInformationJobObject = kernel32.NewProc("QueryInformationJobObject")
)

// launch starts the server without a console. It inherits only its standard
// streams, see syscall.StartProcess.
//
// A terminal can hold its processes in a job object that ends them all when
// the terminal closes. The server must be outside of it. If the job does not
// let it out, or jobs around that one still hold it, WMI starts the server, as
// herdr does it.
func launch(c launchCommand) (*process, error) {
	if in, err := inJob(windows.CurrentProcess()); err != nil {
		return nil, err
	} else if !in {
		return launchDirect(c)
	}
	limits, err := jobLimits()
	if err != nil {
		return nil, err
	}
	var flags uint32
	if limits&windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK != 0 {
		flags = windows.CREATE_BREAKAWAY_FROM_JOB
	}
	leaves := limits&(windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK|windows.JOB_OBJECT_LIMIT_SILENT_BREAKAWAY_OK) != 0
	if leaves {
		cmd := c.cmd()
		cmd.SysProcAttr = detached(flags)
		p, err := startProcess(cmd)
		if err != nil {
			return nil, err
		}
		if !stillInJob(cmd.Process.Pid) {
			return p, nil
		}
		p.kill()
		<-p.ended
	}
	p, err := launchWMI(c)
	if err == nil {
		return p, nil
	}
	if leaves || limits&windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE == 0 {
		// Windows does not tell what the outer jobs do. They may well leave
		// the server alone, and there is no other way.
		return startDetached(c, flags)
	}
	return nil, fmt.Errorf("this terminal ends all its programs when it closes, and qcrew cannot start outside of it: %w. "+
		"Use another terminal", err)
}

// detached takes a process no console. A new process group would disable
// Ctrl+C in all programs of the server, so it does without.
func detached(flags uint32) *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS | flags}
}

// launchHolder leaves the jobs of the server, which can have some if it was
// started by hand or by another service.
func launchHolder(c launchCommand) (*process, error) { return launch(c) }

func launchDirect(c launchCommand) (*process, error) { return startDetached(c, 0) }

func startDetached(c launchCommand, flags uint32) (*process, error) {
	cmd := c.cmd()
	cmd.SysProcAttr = detached(flags)
	return startProcess(cmd)
}

// stillInJob reports whether a child is in a job, false if that is unknown.
func stillInJob(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	in, err := inJob(h)
	return err == nil && in
}

// inJob reports whether a process is in any job.
func inJob(process windows.Handle) (bool, error) {
	var in int32
	r, _, err := procIsProcessInJob.Call(uintptr(process), 0, uintptr(unsafe.Pointer(&in)))
	if r == 0 {
		return false, os.NewSyscallError("IsProcessInJob", err)
	}
	return in != 0, nil
}

// jobLimits returns the limit flags of the innermost job of this process.
func jobLimits() (uint32, error) {
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	r, _, err := procQueryInformationJobObject.Call(0, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info), 0)
	if r == 0 {
		return 0, os.NewSyscallError("QueryInformationJobObject", err)
	}
	return info.BasicLimitInformation.LimitFlags, nil
}

// launchWMI has the WMI service start the server, outside of all jobs of this
// process. The server fetches its environment from here.
func launchWMI(c launchCommand) (*process, error) {
	channel := "qcrew-env-" + rand.Text()
	l, err := proto.Listen(channel)
	if err != nil {
		return nil, err
	}
	args := append([]string{c.exe}, c.args...)
	pid, err := createProcessWMI(windows.ComposeCommandLine(append(args, EnvironmentFlag, channel)), c.dir)
	if err != nil {
		_ = l.Close()
		return nil, err
	}
	// It cannot have ended yet: it waits for its environment.
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		_ = l.Close()
		return nil, os.NewSyscallError("OpenProcess", err)
	}
	// A failure shows as the end of the server, which gives up without it.
	go func() { _ = offerEnvironment(l, c.env) }()
	// The handle stays open, so that the id is not used again.
	p := &process{pid: int(pid), kill: func() { _ = windows.TerminateProcess(h, 1) }, ended: make(chan struct{})}
	go func() {
		defer close(p.ended)
		var code uint32
		if _, err := windows.WaitForSingleObject(h, windows.INFINITE); err == nil && windows.GetExitCodeProcess(h, &code) == nil {
			p.ok = code == 0
		}
	}()
	return p, nil
}
