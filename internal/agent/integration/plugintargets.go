package integration

import (
	"fmt"
	"path/filepath"
	"slices"
)

// ompDir follows OMP, which shares the variable of Pi.
func ompDir(e Env) (string, error) {
	if e.Vars["PI_CODING_AGENT_DIR"] != "" {
		return configDir("PI_CODING_AGENT_DIR", "")(e)
	}
	name := e.Vars["PI_CONFIG_DIR"]
	if name == "" {
		name = ".omp"
	}
	if filepath.IsAbs(name) {
		return filepath.Join(name, "agent"), nil
	}
	return configDir("", filepath.Join(name, "agent"))(e)
}

var piDir = configDir("PI_CODING_AGENT_DIR", filepath.Join(".pi", "agent"))

// ompApart refuses an OMP that would load the extensions of Pi as well.
func ompApart(e Env, dir string) error {
	if pi, err := piDir(e); err != nil || pi != dir {
		return nil
	}
	return fmt.Errorf("Pi and OMP use the same folder %s; give them separate ones first", dir)
}

// hermesDir is in the local application data on Windows, unless HOME points
// somewhere else than the user profile.
func hermesDir(e Env) (string, error) {
	if e.Vars["HERMES_HOME"] == "" && e.GOOS == "windows" {
		if home := e.Vars["HOME"]; (home == "" || home == e.Vars["USERPROFILE"]) && e.Vars["LOCALAPPDATA"] != "" {
			e.Vars = map[string]string{"HERMES_HOME": filepath.Join(e.Vars["LOCALAPPDATA"], "hermes")}
		}
	}
	return configDir("HERMES_HOME", ".hermes")(e)
}

// hermes also finds the program that the Windows installer keeps in the folder.
func hermes(e Env, dir string) bool {
	return onPath(e, "hermes") || e.GOOS == "windows" && slices.ContainsFunc([]string{".", "bin", "Scripts"},
		func(sub string) bool { return executable(e.GOOS, filepath.Join(dir, sub, "hermes.exe")) })
}
