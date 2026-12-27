package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/state"
)

// listed returns one column of a list in its order.
func listed(t *testing.T, column string, args ...string) []string {
	t.Helper()
	out, _ := ctl(t, "", 0, append(args, "--output", "json")...)
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatal(err)
	}
	var values []string
	for _, r := range rows {
		s, _ := r[column].(string)
		values = append(values, s)
	}
	return values
}

func wantListed(t *testing.T, want, column string, args ...string) {
	t.Helper()
	if got := strings.Join(listed(t, column, args...), " "); got != want {
		t.Errorf("%v %s = %q, want %q", args, column, got, want)
	}
}

func TestControlRenameAndMove(t *testing.T) {
	_, ids, _ := startAnswering(t, "default")
	t.Setenv(envSession, "default")
	ctl(t, "", 0, "space", "create", "--name", "other")

	ctl(t, "", 0, "space", "rename", "w1", "first")
	ctl(t, "", 0, "space", "move", "w2", "1")
	wantListed(t, "other first", "name", "space", "list")
	ctl(t, "", 0, "space", "move", "w1", "99") // past the end means the end
	wantListed(t, "first other", "name", "space", "list")

	ctl(t, "", 0, "tab", "create", "w1", "--name", "b")
	ctl(t, "", 0, "tab", "rename", "w1:t2", "logs")
	ctl(t, "", 0, "tab", "move", "w1:t2", "1")
	wantListed(t, "logs 2", "name", "tab", "list", "--space", "w1")
	ctl(t, "", 0, "tab", "move", "w1:t1", "1", "--space", "w2")
	wantListed(t, "logs 2", "name", "tab", "list", "--space", "w2")

	// Inside a pane the target may be left out.
	t.Setenv(envPane, ids["pane"])
	ctl(t, "", 0, "pane", "rename", "main")
	ctl(t, "", 0, "pane", "split", "--direction", "right")
	wantListed(t, "main ", "name", "pane", "list", "--space", "w1")
	stacks := listed(t, "id", "stack", "list")
	ctl(t, "", 0, "pane", "swap", "--direction", "right")
	wantListed(t, stacks[1]+" "+stacks[0], "id", "stack", "list")
	ctl(t, "", 0, "pane", "swap", "w1:p1", "--with", "w1:p2")
	wantListed(t, stacks[0]+" "+stacks[1], "id", "stack", "list")
	ctl(t, "", 0, "pane", "resize", "--side", "right", "--ratio", "0.7")
	ctl(t, "", 0, "pane", "zoom")
	ctl(t, "", 0, "pane", "zoom")
	ctl(t, "", 0, "pane", "rename", "w1:p1", "")
	wantListed(t, " ", "name", "pane", "list", "--space", "w1")

	ctl(t, "", 2, "space", "move", "w1", "0")
	ctl(t, "", 2, "tab", "move", "w1:t1", "first")
	ctl(t, "", 2, "space", "rename")
	ctl(t, "", 0, "pane", "move", "w1:p2", "--space", "w1") // out of its own stack
	wantListed(t, stacks[0], "id", "stack", "list")
	if _, msg := ctl(t, "", 1, "pane", "swap", "w1:p1", "--with", "w1:p2"); !strings.Contains(msg, "qcrew tab move") {
		t.Errorf("a swap within a stack: %s", msg)
	}
	ctl(t, "", 0, "pane", "move", "w1:p1", "--new-space")
	ctl(t, "", 2, "pane", "move", "w1:p1")
	ctl(t, "", 2, "pane", "swap")
	ctl(t, "", 2, "pane", "swap", "--direction", "left", "--with", "w1:p2")
	ctl(t, "", 2, "pane", "resize", "--side", "right")
	ctl(t, "", 2, "pane", "focus", "--direction", "north")
}

func TestControlKeysAndPaste(t *testing.T) {
	startAnswering(t, "default")
	ctl(t, "", 0, "pane", "wait", "w1:p1", "--text", "echo ready", "--timeout", "60s")

	// Keys and waiting are two commands, what any key causes is found.
	ctl(t, "", 0, "pane", "keys", "w1:p1", "a", "B", "space", "c", "enter", "d", "enter")
	out, _ := ctl(t, "", 0, "pane", "wait", "w1:p1", "--text", "got: aB c", "--timeout", "60s")
	if !strings.Contains(out, "got: aB c") {
		t.Errorf("wait printed %q", out)
	}
	if _, msg := ctl(t, "", 2, "pane", "keys", "w1:p1", "z", "ctrl+nope"); !strings.Contains(msg, "ctrl+nope") {
		t.Errorf("unknown key: %s", msg)
	}
	ctl(t, "", 0, "pane", "paste", "w1:p1", "pasted")
	ctl(t, "", 0, "pane", "keys", "w1:p1", "enter")
	out, _ = ctl(t, "", 0, "pane", "wait", "w1:p1", "--text", "got: pasted", "--timeout", "60s")
	if strings.Contains(out, "zpasted") {
		t.Errorf("a key was sent despite a wrong name: %q", out)
	}
	ctl(t, "from input", 0, "pane", "paste", "w1:p1")
	ctl(t, "", 0, "pane", "keys", "w1:p1", "enter")
	ctl(t, "", 0, "pane", "wait", "w1:p1", "--text", "got: from input", "--timeout", "60s")
}

func TestControlFocusMovesTheAttachedClient(t *testing.T) {
	l, ids, _ := startAnswering(t, "default")
	ctl(t, "", 0, "pane", "split", "w1:p1", "--direction", "right")
	ctl(t, "", 0, "tab", "create", "w1")
	viewer := &link{conn: connect(t, l, "default")}
	if err := viewer.call(api.MethodClientAttach, api.Size{Cols: 80, Rows: 24}, nil); err != nil {
		t.Fatal(err)
	}
	wantPane := func(want state.ID) {
		t.Helper()
		var st api.State
		if err := viewer.call(api.MethodStateGet, nil, &st); err != nil {
			t.Fatal(err)
		}
		if st.View.Pane != want {
			t.Errorf("view shows %s, want %s", st.View.Pane, want)
		}
	}
	first := state.ID(ids["pane"])
	second := state.ID(listed(t, "id", "pane", "list")[1])
	ctl(t, "", 0, "pane", "focus", "w1:p2")
	wantPane(second)
	ctl(t, "", 0, "pane", "focus", "w1:p2", "--direction", "left")
	wantPane(first)
	ctl(t, "", 0, "tab", "focus", "w1:t2")
	ctl(t, "", 0, "tab", "focus", "w1:t1")
	wantPane(first)
}

func TestParseKey(t *testing.T) {
	for name, want := range map[string]api.Key{
		"v": {Rune: 'v'}, "ö": {Rune: 'ö'}, "V": {Rune: 'v', Mods: api.ModShift},
		"+": {Rune: '+'}, "ctrl++": {Rune: '+', Mods: api.ModCtrl}, "space": {Rune: ' '},
		"C-c": {Rune: 'c', Mods: api.ModCtrl}, "ctrl+c": {Rune: 'c', Mods: api.ModCtrl},
		"Alt+x": {Rune: 'x', Mods: api.ModAlt}, "cmd+k": {Rune: 'k', Mods: api.ModSuper},
		"shift+tab": {Code: api.KeyBackTab}, "tab": {Code: api.KeyTab}, "Esc": {Code: api.KeyEscape},
		"up": {Code: api.KeyUp}, "enter": {Code: api.KeyEnter}, "f": {Rune: 'f'},
		"f5": {Code: api.KeyF1 + 4}, "ctrl+alt+delete": {Code: api.KeyDelete, Mods: api.ModCtrl | api.ModAlt},
	} {
		if got, ok := parseKey(name); !ok || got != want {
			t.Errorf("parseKey(%q) = %+v, %v", name, got, ok)
		}
	}
	for _, name := range []string{"", "ctrl", "ctrl+", "nope+a", "a+b", "f0", "f26", "word", "\x1b"} {
		if got, ok := parseKey(name); ok {
			t.Errorf("parseKey(%q) = %+v, want unknown", name, got)
		}
	}
}
