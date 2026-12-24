package pty

import (
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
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

// shellCommand is the default shell as Start runs it: PowerShell reports its
// directory. A shell named in Options.Command is left as it is.
func shellCommand() []string {
	return shellLine(runtime.GOOS, "", os.Getenv("SHELL"), havePwsh(), "auto")
}

// ConfiguredShell is what a pane without a command of its own runs with the
// settings default_shell and shell_mode, and the variables that go with it.
// Without either setting both are nil, and Start takes the default shell.
func ConfiguredShell(shell, mode string) (command, env []string) {
	if strings.TrimSpace(shell) == "" && mode == "auto" {
		return nil, nil
	}
	command = shellLine(runtime.GOOS, shell, os.Getenv("SHELL"), havePwsh(), mode)
	// A login shell is the one its programs find in SHELL.
	if runtime.GOOS != "windows" && strings.TrimSpace(shell) != "" && slices.Contains(command, "-l") {
		if path, err := exec.LookPath(command[0]); err == nil {
			env = []string{"SHELL=" + path}
		}
	}
	return command, env
}

// plainShell takes the arguments of shellCommand out of a process again: it is
// a shell at its prompt, not one that runs a command.
func plainShell(args []string) []string {
	if len(args) > 1 && args[len(args)-1] == promptReport {
		return args[:1]
	}
	return args
}

// DefaultCommand is the shell to start when neither Options.Command nor a
// setting names one: $SHELL, then /bin/sh; on Windows pwsh.exe, then
// powershell.exe. Only macOS starts a login shell.
func DefaultCommand() []string {
	return defaultCommand(runtime.GOOS, os.Getenv("SHELL"), havePwsh())
}

func havePwsh() bool {
	if runtime.GOOS != "windows" {
		return false
	}
	_, err := exec.LookPath("pwsh.exe")
	return err == nil
}

func defaultCommand(goos, shell string, pwsh bool) []string {
	cmd := shellLine(goos, "", shell, pwsh, "auto")
	if goos == "windows" {
		return cmd[:1]
	}
	return cmd
}

// shellLine follows herdr (src/pane.rs), Apache-2.0: the configured shell wins,
// auto starts a login shell on macOS only, and on Windows only a POSIX shell
// has a login flag.
func shellLine(goos, configured, env string, pwsh bool, mode string) []string {
	shell := strings.TrimSpace(configured)
	if shell == "" {
		switch {
		case goos == "windows" && pwsh:
			shell = "pwsh.exe"
		case goos == "windows":
			shell = "powershell.exe"
		default:
			if shell = strings.TrimSpace(env); shell == "" {
				shell = "/bin/sh"
			}
		}
	}
	name := shell
	if goos == "windows" {
		name = strings.TrimSuffix(strings.ToLower(shell[strings.LastIndexAny(shell, `/\`)+1:]), ".exe")
	}
	cmd := []string{shell}
	if mode == "login" || mode != "non_login" && goos == "darwin" {
		if goos != "windows" || slices.Contains(posixShells, name) {
			cmd = append(cmd, "-l")
		}
	}
	if goos == "windows" && (name == "pwsh" || name == "powershell") {
		cmd = append(cmd, "-NoExit", "-Command", promptReport)
	}
	return cmd
}

var posixShells = []string{"sh", "bash", "zsh", "ksh", "dash", "ash", "mksh", "fish", "csh", "tcsh"}
