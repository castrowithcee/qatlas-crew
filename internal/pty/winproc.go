package pty

import "strings"

// The choice of the foreground program on Windows lives here without build
// tags so that every platform tests it.

// windowsName returns a program path as Process.Name shows it on Windows: the
// file name without directory and without the .exe extension.
func windowsName(path string) string {
	name := path[strings.LastIndexAny(path, `\/`)+1:]
	if n := len(name) - len(".exe"); n > 0 && strings.EqualFold(name[n:], ".exe") {
		name = name[:n]
	}
	return name
}

// isWindowsShell reports whether a program, named as windowsName returns it,
// is a shell that runs each command as its direct child.
func isWindowsShell(name string) bool {
	for _, s := range []string{"cmd", "pwsh", "powershell"} {
		if strings.EqualFold(name, s) {
			return true
		}
	}
	return false
}

// winChild is a direct child of the program in the job.
type winChild struct {
	pid     uint32
	created uint64 // creation time, larger is newer
}

// windowsForeground stands in for the foreground process group, which
// Windows does not have. A shell runs each command as its direct child, so
// its newest child is in the foreground, else the shell. Any other program
// is in the foreground itself, as its group would be on Unix, even while
// helpers it started run.
func windowsForeground(program uint32, name string, children []winChild) uint32 {
	if !isWindowsShell(name) {
		return program
	}
	best := winChild{pid: program}
	for _, c := range children {
		if best.pid == program || c.created > best.created {
			best = c
		}
	}
	return best.pid
}
