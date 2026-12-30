//go:build unix

package scenario

import "os/exec"

// shellCommand runs line as the SSH service of this system would.
func shellCommand(line string) *exec.Cmd { return exec.Command("/bin/sh", "-c", line) }
