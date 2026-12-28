package ui

import (
	"slices"

	"github.com/castrowithcee/qatlas-kit/snippets"
)

// The shell that the values of a snippet are quoted for.

// snippetShell is the shell of the list in front of program, which decides over
// the snippets that store a shell. For an unknown one it is sh, as in the kit.
func snippetShell(program string) string {
	switch programKey(program) {
	case "pwsh", "powershell":
		return snippets.ShellPowerShell
	}
	return snippets.ShellSh
}

// shellFor is the shell that a line for program is quoted for. Where program
// does not tell, a snippet for Windows alone is read by PowerShell.
func shellFor(program string, systems []string) string {
	switch programKey(program) {
	case "sh", "bash", "zsh", "dash", "ash", "ksh", "fish", "cmd":
		return snippets.ShellSh
	}
	if slices.Equal(systems, []string{snippets.OSWindows}) {
		return snippets.ShellPowerShell
	}
	return snippetShell(program)
}

// fitted is sn as it is read in front of program: a command that stores no
// shell takes the one there. It is never what gets written to a file.
func fitted(sn snippets.Snippet, program string) snippets.Snippet {
	if sn.KindOf() == snippets.KindCommand && sn.Shell == "" && shellFor(program, sn.OS) == snippets.ShellPowerShell {
		sn.Shell = snippets.ShellPowerShell
	}
	return sn
}

// at is u with its values quoted for program.
func (u snippetUse) at(program string) snippetUse {
	switch {
	case u.listed.Script != nil:
		u.shell = shellFor(program, u.listed.Script.OS)
	case u.listed.Snippet != nil:
		u.sn = fitted(u.listed.Snippet.Snippet, program)
		u.shell = u.sn.ShellOf()
	}
	return u
}

// stale reports whether the line of u is quoted for another shell than program
// takes.
func (u snippetUse) stale(program string) bool {
	if sn := u.listed.Snippet; sn != nil {
		if sn.KindOf() == snippets.KindText {
			return false
		}
		if sn.Shell != "" {
			return sn.Shell != snippetShell(program)
		}
	}
	return u.at(program).shell != u.shell
}
