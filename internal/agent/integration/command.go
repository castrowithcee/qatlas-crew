package integration

import (
	"encoding/base64"
	"encoding/binary"
	"strings"
	"unicode/utf16"
)

// hookCommand is the entry with which an agent runs the script at path.
func hookCommand(goos, path string) string {
	if goos == "windows" {
		return `powershell -NoProfile -ExecutionPolicy Bypass -File "` + strings.ReplaceAll(path, `"`, `\"`) + `"`
	}
	return "bash '" + strings.ReplaceAll(path, "'", `'"'"'`) + "'"
}

// encodedCommand is for Antigravity, which on Windows needs the path encoded.
func encodedCommand(goos, path string) string {
	if goos != "windows" {
		return hookCommand(goos, path)
	}
	return encodePowershell(powershellCall(path))
}

// powershellCall is the PowerShell expression that runs the script at path.
func powershellCall(path string) string { return "& '" + strings.ReplaceAll(path, "'", "''") + "'" }

func encodePowershell(expression string) string {
	var script []byte
	for _, u := range utf16.Encode([]rune(expression)) {
		script = binary.LittleEndian.AppendUint16(script, u)
	}
	return "powershell -NoProfile -ExecutionPolicy Bypass -EncodedCommand " +
		base64.StdEncoding.EncodeToString(script)
}

// grokCommand runs the script with sh, as Grok documents it.
func grokCommand(goos, path string) string {
	command := hookCommand(goos, path)
	if rest, ok := strings.CutPrefix(command, "bash "); ok {
		return "sh " + rest
	}
	return command
}
