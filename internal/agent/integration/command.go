package integration

import "strings"

// hookCommand is the entry with which an agent runs the script at path.
func hookCommand(goos, path string) string {
	if goos == "windows" {
		return `powershell -NoProfile -ExecutionPolicy Bypass -File "` + strings.ReplaceAll(path, `"`, `\"`) + `"`
	}
	return "bash '" + strings.ReplaceAll(path, "'", `'"'"'`) + "'"
}
