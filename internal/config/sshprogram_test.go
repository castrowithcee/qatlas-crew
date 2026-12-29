package config

import (
	"path/filepath"
	"testing"
)

func TestSSHProgram(t *testing.T) {
	abs := filepath.Join(t.TempDir(), "open ssh", "ssh")
	for value, wrong := range map[string]bool{"": false, abs: false, "ssh": true, "bin/ssh": true} {
		cfg, problems := Parse("config.yaml", []byte("format: 1\nssh_program: '"+value+"'\n"))
		// A wrong value stays: it is refused where ssh would start, instead of taking another program.
		if (len(problems) > 0) != wrong || cfg.SSHProgram != value {
			t.Errorf("%q: %q, %v", value, cfg.SSHProgram, problems)
		}
	}
	if Default().SSHProgram != "" {
		t.Error("the default is not the ssh in PATH")
	}
}
