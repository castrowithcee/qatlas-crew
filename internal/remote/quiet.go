package remote

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// quietConfig writes a configuration that puts what must not happen, and lines, before that of the user. Unlike
// options on the command line, it also holds for the ssh that ssh starts for a jump host. The caller removes the file.
func (s SSH) quietConfig(lines ...string) (string, error) {
	lines = append([]string{"BatchMode yes", "NumberOfPasswordPrompts 0", "StrictHostKeyChecking yes",
		"UpdateHostKeys no", "AddKeysToAgent no", "PermitLocalCommand no", "ForwardAgent no",
		// An open shared connection of the user to a jump host may be used. With ControlPersist, ssh would discard why
		// the way through one failed.
		"ControlMaster no", "ControlPersist no"}, lines...)
	if s.Config != "" {
		// Not included: ssh is stricter about the rights of an included file than about one named with -F, and that of
		// Git for Windows takes a path with a drive letter for a relative one.
		data, err := os.ReadFile(s.Config)
		if err != nil {
			return "", err
		}
		lines = append(lines, string(data))
	} else {
		// shortcut: the file of the system is taken to be in the usual place, add others if an ssh reads another.
		lines = append(lines, `Include "~/.ssh/config"`, `Include "/etc/ssh/ssh_config"`)
		if data := os.Getenv("ProgramData"); runtime.GOOS == "windows" && data != "" {
			lines = append(lines, `Include "`+filepath.ToSlash(filepath.Join(data, "ssh", "ssh_config"))+`"`)
		}
	}
	f, err := os.CreateTemp("", "qcrew-ssh-*.conf")
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(strings.Join(lines, "\n") + "\n")
	if err = errors.Join(err, f.Close()); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return filepath.ToSlash(f.Name()), nil
}

// readBy makes cmd, an ssh with config after -F, read it from its folder where needed. ssh hands that name to a shell
// for a jump host, without quotes: what a shell would read in another way stays out of it.
func readBy(cmd *exec.Cmd, config string) {
	if Word(config) == config {
		return
	}
	cmd.Dir = filepath.Dir(config)
	cmd.Args[slices.Index(cmd.Args, config)] = filepath.Base(config)
}
