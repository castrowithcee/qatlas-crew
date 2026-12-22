//go:build windows

package cli

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func alive(pid int) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	ev, err := windows.WaitForSingleObject(h, 0)
	return err == nil && ev == uint32(windows.WAIT_TIMEOUT)
}

// newTerminalJob returns a job like that of a terminal that ends its programs
// when it closes.
func newTerminalJob(t *testing.T, limits uint32) windows.Handle {
	t.Helper()
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | limits
	set := windows.NewLazySystemDLL("kernel32.dll").NewProc("SetInformationJobObject")
	if r, _, err := set.Call(uintptr(job), windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info)); r == 0 {
		windows.CloseHandle(job)
		t.Fatal(err)
	}
	return job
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
			h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(c.cmd.Process.Pid))
			if err != nil {
				t.Fatal(err)
			}
			err = windows.AssignProcessToJobObject(job, h)
			windows.CloseHandle(h)
			if err != nil {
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
