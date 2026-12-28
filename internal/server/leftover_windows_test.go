package server

import (
	"os"
	"os/exec"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-crew/internal/api"
)

func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &windows.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP}
}

// leftoverLaunch runs the test program in a terminal that stays.
func leftoverLaunch() api.Launch {
	return api.Launch{
		Command: []string{"cmd", "/d", "/c", os.Args[0] + " -test.run=TestLeftoverProgram & pause"},
		Env:     []string{envLeftover + "=launch"},
	}
}

// startRoles has nothing to start: only members of the job objects are examined.
func startRoles(*testing.T, string, string) {}
