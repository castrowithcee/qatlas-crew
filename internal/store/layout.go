// Package store owns the on-disk layout under the Qatlas Crew home directory
// and the writing of versioned state files.
package store

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// EnvHome overrides the home directory of Qatlas Crew, for tests and separate
// installations.
const EnvHome = "QCREW_HOME"

// Layout names the files and folders below one home directory.
type Layout struct{ Root string }

// Home returns the layout for QCREW_HOME, or ~/.qatlas/crew when it is unset.
func Home() (Layout, error) {
	if dir := os.Getenv(EnvHome); dir != "" {
		return Layout{Root: filepath.Clean(dir)}, nil
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return Layout{}, fmt.Errorf("find home directory: %w (set %s to choose one)", err, EnvHome)
	}
	return Layout{Root: filepath.Join(h, ".qatlas", "crew")}, nil
}

// SnippetsDir is the folder of the sources of snippets. Other Qatlas tools
// share it, so EnvHome does not move it.
func SnippetsDir() (string, error) {
	h, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home directory: %w", err)
	}
	return filepath.Join(h, ".qatlas", "snippets"), nil
}

// FavoritesFile is the list of favorites, which other Qatlas tools share.
func FavoritesFile() (string, error) {
	h, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home directory: %w", err)
	}
	return filepath.Join(h, ".qatlas", "files", "favorites.yaml"), nil
}

// LimitsFile holds the limits of long files and functions, which other Qatlas tools share.
func LimitsFile() (string, error) {
	h, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home directory: %w", err)
	}
	return filepath.Join(h, ".qatlas", "limits.yaml"), nil
}

// ConfigFile is the settings file.
func (l Layout) ConfigFile() string { return filepath.Join(l.Root, "config.yaml") }

// State holds saved sessions.
func (l Layout) State() string { return filepath.Join(l.Root, "state") }

// Cache holds data that can be rebuilt.
func (l Layout) Cache() string { return filepath.Join(l.Root, "cache") }

// Run holds runtime files such as sockets.
func (l Layout) Run() string { return filepath.Join(l.Root, "run") }

// Logs holds log files.
func (l Layout) Logs() string { return filepath.Join(l.Root, "logs") }

// Plugins holds installed plugins.
func (l Layout) Plugins() string { return filepath.Join(l.Root, "plugins") }

// Sentinel holds the switch, the program, the rules and the logs of the protection against dangerous commands.
// It is not created on its own.
func (l Layout) Sentinel() string { return filepath.Join(l.Root, "sentinel") }

// Tools holds the programs that Crew downloads, such as Node.js.
func (l Layout) Tools() string { return filepath.Join(l.Root, "tools") }

// AgentRules holds the user's own rules for the detection of agents. It is not
// created on its own.
func (l Layout) AgentRules() string { return filepath.Join(l.Root, "agent-detection") }

// AgentRulesCache holds downloaded detection rules. It is not created on its
// own.
func (l Layout) AgentRulesCache() string { return filepath.Join(l.Cache(), "agent-detection") }

// Dirs lists the root and all folders Ensure creates.
func (l Layout) Dirs() []string {
	return []string{l.Root, l.State(), l.Cache(), l.Run(), l.Logs(), l.Plugins()}
}

// Ensure creates the root and its folders and limits them to the current user
// (0700 on Linux and macOS, also for folders that already exist).
// shortcut: on Windows the folders keep the access rights of the user profile,
// upgrade when a profile outside the user's own tree is supported.
func (l Layout) Ensure() error {
	for _, d := range l.Dirs() {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return fmt.Errorf("create %s: %w", d, err)
		}
		if runtime.GOOS == "windows" {
			continue
		}
		if err := os.Chmod(d, 0o700); err != nil {
			return fmt.Errorf("restrict %s to the current user: %w", d, err)
		}
	}
	return nil
}
