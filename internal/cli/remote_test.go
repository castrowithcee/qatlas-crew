package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/remote"
	"github.com/castrowithcee/qatlas-crew/internal/store"
)

// The cases follow herdr (src/remote/attach.rs, tests of extract_remote_args).
func TestParseRemote(t *testing.T) {
	for _, tt := range []struct {
		args                  string
		target, session, keys string
		wrong                 string
	}{
		{args: "--remote host", target: "host", session: "default"},
		{args: "--remote=user@host --session work", target: "user@host", session: "work"},
		{args: "--remote-keybindings=server --remote host", target: "host", session: "default", keys: "server"},
		{args: "--remote host --remote-keybindings local", target: "host", session: "default", keys: "local"},
		{args: "--remote", wrong: "missing value for --remote"},
		{args: "--remote=", wrong: "missing value for --remote"},
		{args: "--remote a --remote b", wrong: "only be given once"},
		{args: "--remote -oProxyCommand=x", wrong: "must not start with '-'"},
		{args: "--remote-keybindings=server", wrong: "need --remote"},
		{args: "--remote a --remote-keybindings=x", wrong: "'local' or 'server'"},
		{args: "--remote a --remote-keybindings=local --remote-keybindings=server", wrong: "only be given once"},
		{args: "--remote a extra", wrong: "unknown argument"},
	} {
		target, _, session, keys, err := parseRemote(strings.Fields(tt.args))
		switch {
		case tt.wrong != "":
			if err == nil || !strings.Contains(err.Error(), tt.wrong) {
				t.Errorf("%s: %v, want %q", tt.args, err, tt.wrong)
			}
		case err != nil || target != tt.target || session != tt.session || keys != tt.keys:
			t.Errorf("%s = %q %q %q %v", tt.args, target, session, keys, err)
		}
	}
}

// Nothing of the target gets into the name of a file.
func TestFarFile(t *testing.T) {
	f := &far{ssh: remote.SSH{Target: "../../x", Layout: store.Layout{Root: "/q"}}, session: "work"}
	other := &far{ssh: f.ssh, session: "default"}
	dir, name := filepath.Split(f.file())
	if filepath.Clean(dir) != filepath.Join("/q", "state", "remote") || len(name) != 32 || f.file() == other.file() {
		t.Error(f.file(), other.file())
	}
}
