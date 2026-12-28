package session

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-crew/internal/pty"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// KeptError says that a session is deleted while temporary folders of its
// terminals are still in use.
type KeptError struct{ Folders []string }

func (e *KeptError) Error() string {
	return "these temporary folders are still in use and stay: " + strings.Join(e.Folders, ", ")
}

// DoneTitle tells the user interface that the deletion itself was done.
func (e *KeptError) DoneTitle() string { return "Session deleted" }

// removeTemp removes the temporary folders of the terminals of the session and
// returns those that stay: processes of theirs run, or they cannot be removed.
// The session has no server and no holder.
func (s *Session) removeTemp() (kept []string) {
	t := store.Temp{Dir: s.layout.Tmp(), Session: s.name}
	panes := t.Panes()
	if len(panes) == 0 {
		return nil
	}
	found, err := pty.Leftovers(s.name, nil)
	busy := map[string]bool{}
	for _, l := range found {
		busy[l.Pane] = true
	}
	for _, pane := range panes {
		if err != nil || busy[pane] || t.Remove(pane) != nil {
			kept = append(kept, t.Path(pane))
		}
	}
	return kept
}

// paneTemp are the variables that name the temporary folder of a terminal.
var paneTemp = []string{"TMPDIR", "TEMP", "TMP", "CLAUDE_CODE_TMPDIR"}

// withoutPaneTemp is env for a process that outlives the terminals: one that
// is started from a terminal must not keep its folder below tmp, which goes
// with it. Windows has no temporary folder without the variables, so there TEMP
// and TMP get that of the user again.
func withoutPaneTemp(env []string, tmp string) []string {
	var dropped []string
	env = slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		name, value, _ := strings.Cut(kv, "=")
		if runtime.GOOS == "windows" {
			name = strings.ToUpper(name)
		}
		if !slices.Contains(paneTemp, name) || !below(value, tmp) {
			return false
		}
		dropped = append(dropped, name)
		return true
	})
	if runtime.GOOS != "windows" {
		return env
	}
	local, err := os.UserCacheDir() // %LocalAppData%
	if err != nil {
		return env
	}
	for _, name := range dropped {
		if name == "TEMP" || name == "TMP" {
			env = append(env, name+"="+filepath.Join(local, "Temp"))
		}
	}
	return env
}

// below reports whether path is dir or in it, however it is spelled. The path
// need not be there any more.
func below(path, dir string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	if rel, err := filepath.Rel(dir, path); err == nil && filepath.IsLocal(rel) {
		return true
	}
	want, err := os.Stat(dir)
	if err != nil {
		return false
	}
	// Through links, and in other letters where the file system ignores case.
	for at := filepath.Clean(path); ; at = filepath.Dir(at) {
		if info, err := os.Stat(at); err == nil && os.SameFile(info, want) {
			return true
		}
		if filepath.Dir(at) == at {
			return false
		}
	}
}
