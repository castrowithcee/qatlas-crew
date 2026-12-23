package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/castrowithcee/qatlas-crew/internal/release"
	"github.com/castrowithcee/qatlas-crew/internal/session"
)

// exitStatus is the exit code of the program that took over the terminal.
type exitStatus int

func (s exitStatus) Error() string { return "exit status " + strconv.Itoa(int(s)) }

// updateClient installs version for the client that has just left s and hands the terminal to the program that is
// installed then. again reports that the update failed, so the caller shows the session with this program.
func updateClient(s *session.Session, version string, stdout io.Writer) (again bool, err error) {
	release.CleanUp()
	fmt.Fprintf(stdout, "Updating qcrew to %s.\n", version)
	up, err := release.New()
	installed := false
	if err == nil {
		installed, _, err = installAndRestart(context.Background(), up, version, downloadProgress(stdout, version))
	}
	if err != nil {
		// The session covers the screen, so the message waits to be read.
		fmt.Fprintf(stdout, "qcrew: %v\nPress Enter to return to session %q.\n", err, s.Name())
		if _, err := bufio.NewReader(os.Stdin).ReadString('\n'); err != nil {
			return false, fmt.Errorf("read from the terminal: %w", err)
		}
	}
	if !installed {
		return true, nil
	}
	if err := takeOver(up.Program(), "session", "attach", s.Name()); err != nil {
		return false, fmt.Errorf("version %s is installed, but did not take over (%w). Run qcrew again", version, err)
	}
	return false, nil
}
