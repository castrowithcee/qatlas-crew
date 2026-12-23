package pty

import (
	"os"
	"os/exec"
	"runtime"
)

// promptReport makes PowerShell tell its directory at each prompt, as OSC 9;9,
// and keeps the directory of its process in line, which Set-Location does not.
// It wraps the prompt the profile has left, which runs first so that it still
// sees $?. It must not hold double quotes: PowerShell reads its command line
// by rules of its own.
//
// Adapted from herdr (src/pane.rs), Apache-2.0.
const promptReport = `if ($null -eq $global:__QcrewPrompt) { $global:__QcrewPrompt = $function:prompt; ` +
	`function global:prompt { $out = @(& $global:__QcrewPrompt) -join ' '; ` +
	`$loc = $ExecutionContext.SessionState.Path.CurrentLocation; ` +
	`if ($loc.Provider.Name -eq 'FileSystem') { ` +
	`try { [Environment]::CurrentDirectory = $loc.ProviderPath } catch {}; ` +
	`$esc = [string][char]27; $out += $esc + ']9;9;' + $loc.ProviderPath + $esc + '\' }; $out } }`

// CommandShell runs a line of shell text in the usual shell of the system.
func CommandShell(command string) []string {
	return commandShell(runtime.GOOS, os.Getenv("ComSpec"), command)
}

func commandShell(goos, comspec, command string) []string {
	if goos != "windows" {
		return []string{"/bin/sh", "-c", command}
	}
	if comspec == "" {
		comspec = "cmd.exe"
	}
	// Passed as written, see windowsCommandLine. With /s cmd removes just the outer quotes.
	return []string{comspec, "/d", "/s", "/c", `"` + command + `"`}
}

// shellCommand is DefaultCommand as Start runs it: PowerShell reports its
// directory. A shell named in Options.Command is left as it is.
func shellCommand() []string {
	cmd := DefaultCommand()
	if runtime.GOOS == "windows" {
		cmd = append(cmd, "-NoExit", "-Command", promptReport)
	}
	return cmd
}

// plainShell takes the arguments of shellCommand out of a process again: it is
// a shell at its prompt, not one that runs a command.
func plainShell(args []string) []string {
	if len(args) > 1 && args[len(args)-1] == promptReport {
		return args[:1]
	}
	return args
}

// DefaultCommand is the shell to start when Options.Command is empty: $SHELL,
// then /bin/sh; on Windows pwsh.exe, then powershell.exe. Only macOS starts a
// login shell.
func DefaultCommand() []string {
	havePwsh := false
	if runtime.GOOS == "windows" {
		_, err := exec.LookPath("pwsh.exe")
		havePwsh = err == nil
	}
	return defaultCommand(runtime.GOOS, os.Getenv("SHELL"), havePwsh)
}

func defaultCommand(goos, shell string, havePwsh bool) []string {
	switch {
	case goos == "windows" && havePwsh:
		return []string{"pwsh.exe"}
	case goos == "windows":
		return []string{"powershell.exe"}
	case shell == "":
		shell = "/bin/sh"
	}
	if goos == "darwin" {
		return []string{shell, "-l"}
	}
	return []string{shell}
}
