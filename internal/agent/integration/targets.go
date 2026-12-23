package integration

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:embed assets
var assets embed.FS

// target is one agent with an integration.
type target struct {
	id, name string
	version  int // of the hook script
	// dir is the settings folder of the agent.
	dir func(Env) (string, error)
	// found reports whether the agent is on the machine.
	found func(e Env, dir string) bool
	// script is where the hook script goes.
	script func(e Env, dir string) string
	// settings plans the entries that make the agent run command.
	settings func(dir, command string, remove bool) ([]*edit, error)
}

var targets = []target{
	{
		id: "claude", name: "Claude Code", version: 1,
		dir:   configDir("CLAUDE_CONFIG_DIR", ".claude"),
		found: func(e Env, _ string) bool { return onPath(e, "claude") },
		script: func(e Env, dir string) string {
			return filepath.Join(dir, "hooks", scriptName(e.GOOS))
		},
		settings: claudeSettings,
	},
	{
		id: "codex", name: "Codex", version: 1,
		dir:   configDir("CODEX_HOME", ".codex"),
		found: func(e Env, dir string) bool { return onPath(e, "codex") || standaloneCodex(e, dir) },
		script: func(e Env, dir string) string {
			return filepath.Join(dir, scriptName(e.GOOS))
		},
		settings: codexSettings,
	},
}

// Claude's documented start reasons. Other programs that read these settings
// use further ones; this keeps their hook process from starting.
const claudeMatcher = "^(startup|resume|clear|compact|fork)$"

func claudeSettings(dir, command string, remove bool) ([]*edit, error) {
	f, err := planHooks(filepath.Join(dir, "settings.json"), newGroup(claudeMatcher, command), remove)
	if err != nil {
		return nil, err
	}
	return []*edit{f}, nil
}

// codexSettings leaves the feature switch on when removing: other hooks may
// need it.
func codexSettings(dir, command string, remove bool) ([]*edit, error) {
	hooks, err := planHooks(filepath.Join(dir, "hooks.json"), newGroup("", command), remove)
	if err != nil || remove {
		return []*edit{hooks}, err
	}
	config, err := readConfig(filepath.Join(dir, "config.toml"))
	if err != nil {
		return nil, err
	}
	if config.data, err = enableCodexHooks(config.old); err != nil {
		return nil, fmt.Errorf("%s: %w", config.path, err)
	}
	return []*edit{hooks, config}, nil
}

func planHooks(path string, group hookGroup, remove bool) (*edit, error) {
	f, err := readConfig(path)
	if err != nil {
		return nil, err
	}
	if remove {
		err = f.planRemoval(group)
	} else {
		f.data, err = addHook(f.old, group)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return f, nil
}

// planRemoval takes the own entries out. If the file is what installing made
// of a backup, or of no file, that is restored to the byte.
func (f *edit) planRemoval(group hookGroup) error {
	f.data = f.old
	if !f.exists {
		return nil
	}
	rest, err := removeHook(f.old, group)
	if err != nil || bytes.Equal(rest, f.old) {
		return err
	}
	f.data = rest
	installs := func(before []byte) bool {
		after, err := addHook(before, group)
		return err == nil && bytes.Equal(after, f.old)
	}
	backups, err := f.store.Backups()
	if err != nil {
		return err
	}
	for _, b := range backups {
		before, err := f.store.ReadBackup(b.Name)
		if err != nil {
			return err
		}
		if clean, err := removeHook(before, group); err == nil && bytes.Equal(clean, before) && installs(before) {
			f.data = before
			return nil
		}
	}
	if info, err := os.Lstat(f.path); err == nil && info.Mode().IsRegular() && installs(nil) {
		f.remove = true
	}
	return nil
}

func configDir(variable, name string) func(Env) (string, error) {
	return func(e Env) (string, error) {
		dir := e.Vars[variable]
		switch {
		case dir == "":
			if e.Home == "" {
				return "", errors.New("the home folder is not set")
			}
			dir = filepath.Join(e.Home, name)
		case dir == "~" || strings.HasPrefix(dir, "~/") || strings.HasPrefix(dir, `~\`):
			if e.Home == "" {
				return "", errors.New("the home folder is not set")
			}
			dir = filepath.Join(e.Home, dir[1:])
		}
		if !filepath.IsAbs(dir) {
			return "", fmt.Errorf("the settings folder %q is not an absolute path", dir)
		}
		return dir, nil
	}
}

func scriptName(goos string) string {
	if goos == "windows" {
		return "qcrew-agent-state.ps1"
	}
	return "qcrew-agent-state.sh"
}

func asset(id, goos string) ([]byte, error) {
	return assets.ReadFile("assets/" + id + filepath.Ext(scriptName(goos)))
}

func ownScript(data []byte, id string) bool {
	return bytes.Contains(data, []byte("# QCREW_INTEGRATION_ID="+id+"\n")) ||
		bytes.Contains(data, []byte("# QCREW_INTEGRATION_ID="+id+"\r\n"))
}

func onPath(e Env, name string) bool {
	names := []string{name}
	if e.GOOS == "windows" {
		names = []string{name, name + ".exe", name + ".cmd", name + ".bat", name + ".ps1"}
	}
	for _, dir := range filepath.SplitList(e.Vars["PATH"]) {
		if !filepath.IsAbs(dir) {
			continue
		}
		for _, n := range names {
			if executable(e.GOOS, filepath.Join(dir, n)) {
				return true
			}
		}
	}
	return false
}

func executable(goos, path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && (goos == "windows" || info.Mode().Perm()&0o111 != 0)
}

// standaloneCodex finds a Codex that is not on the search path.
func standaloneCodex(e Env, dir string) bool {
	releases := filepath.Join(dir, "packages", "standalone", "releases")
	entries, err := os.ReadDir(releases)
	if err != nil {
		return false
	}
	name := "codex"
	if e.GOOS == "windows" {
		name = "codex.exe"
	}
	for _, entry := range entries {
		if executable(e.GOOS, filepath.Join(releases, entry.Name(), "bin", name)) {
			return true
		}
	}
	return false
}
