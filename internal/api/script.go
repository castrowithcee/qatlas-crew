package api

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"strings"
	"unicode"
)

// The scripts of snippets lie on the machine of the client. One that is to run in a pane of another machine is copied
// into a folder that the server there chooses.
const (
	// MethodScriptFolder says where MethodScriptKeep puts the scripts.
	MethodScriptFolder = "script.folder" // -, ScriptFolder
	// MethodScriptKeep sends a script in parts, which come in order, one script at a time on a connection. The answer
	// to the last one says where it lies.
	MethodScriptKeep = "script.keep" // ScriptKeep, ScriptKept
	// MaxScript is the size of the largest script in bytes.
	MaxScript = 1 << 20

	// scriptNameMost is how many characters of its own name a kept script has.
	scriptNameMost = 40
)

// ScriptFolder is the folder of the kept scripts.
type ScriptFolder struct {
	Path string `json:"path"`
}

// ScriptKeep is the part of a script that starts at Offset. The part at 0 starts a new one and drops an earlier one
// that is not complete.
type ScriptKeep struct {
	Name   string `json:"name"`
	Size   int    `json:"size"`
	Offset int    `json:"offset"`
	Data   []byte `json:"data"`
}

// ScriptKept says where a script lies, nothing before its last part.
type ScriptKept struct {
	Path string `json:"path,omitempty"`
}

func init() {
	maps.Copy(fieldDocs, map[string]string{
		"api.ScriptFolder.path": "folder of the copied scripts on the machine of the server",
		"api.ScriptKeep.name":   "name of the file, whose ending is kept; what no file name may hold is replaced",
		"api.ScriptKeep.size":   "size of the whole script in bytes, at most 1 MiB",
		"api.ScriptKeep.offset": "where the part starts, 0 for a new script",
		"api.ScriptKeep.data":   "bytes of the part, base64",
		"api.ScriptKept.path":   "file of the script, only in the answer to the last part",
	})
}

// ScriptFile is the name of the file that keeps a script with this content. Another content has another name, so a file
// never changes. It begins with a number, so it is no option, no hidden file and no device of Windows.
func ScriptFile(name string, content []byte) string {
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("-_.", r) {
			return r
		}
		return '_'
	}, strings.ToValidUTF8(name, "_"))
	name = strings.TrimRight(name, ".") // which Windows drops
	if long := []rune(name); len(long) > scriptNameMost {
		name = string(long[len(long)-scriptNameMost:])
	}
	sum := sha256.Sum256(content)
	return fmt.Sprintf("%x-%s", sum[:8], name)
}
