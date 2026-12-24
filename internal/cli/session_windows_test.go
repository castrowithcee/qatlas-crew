//go:build windows

package cli

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// newTerminalJob returns a job like that of a terminal that ends its programs
// when it closes.
func newTerminalJob(t *testing.T, limits uint32) windows.Handle {
	t.Helper()
	job, err := newJob(limits)
	if err != nil {
		t.Fatal(err)
	}
	return job
}

func newJob(limits uint32) (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | limits
	set := windows.NewLazySystemDLL("kernel32.dll").NewProc("SetInformationJobObject")
	if r, _, err := set.Call(uintptr(job), windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info)); r == 0 {
		windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

func joinJob(job windows.Handle, pid int) error {
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return windows.AssignProcessToJobObject(job, h)
}

func TestServerLeavesTheJobOfItsTerminal(t *testing.T) {
	tests := map[string]uint32{
		"breakaway allowed":   windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK,
		"silent breakaway":    windows.JOB_OBJECT_LIMIT_SILENT_BREAKAWAY_OK,
		"breakaway forbidden": 0,
	}
	for name, limits := range tests {
		t.Run(name, func(t *testing.T) {
			l, tr := newHome(t), track(t)
			job := newTerminalJob(t, limits)
			closeJob := func() {
				if job != 0 {
					windows.CloseHandle(job)
					job = 0
				}
			}
			t.Cleanup(closeJob)
			secret := "only-for-the-program ü"
			c := startClient(t, "job", tr, withValue(secret))
			if err := joinJob(job, c.cmd.Process.Pid); err != nil {
				t.Fatal(err)
			}
			c.release()
			c.waitReady()
			tr.waitLive(t, 1)
			pid := serverPID(t, l, "job")

			closeJob()
			c.waitEnd() // the job has ended the client
			tr.waitBeats(t)
			checkReport(t, tr, secret)
			qcrew(t, 0, "stop", "job")
			waitGone(t, pid)
			tr.waitLive(t, 0)
			checkLog(t, l, "job", secret, "program up")
		})
	}
}
